/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
)

var ownedPVCSuffixes = []string{"-workspace", "-cache"}

func newOwnershipKoolna(name string) *koolnav1alpha1.Koolna {
	return &koolnav1alpha1.Koolna{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: koolnav1alpha1.KoolnaSpec{
			Repo:         "https://github.com/owner/repo",
			Branch:       "main",
			GitSecretRef: "git-creds",
			Image:        "ghcr.io/buvis/koolna-base:latest",
			Storage:      resource.MustParse("1Gi"),
		},
	}
}

func reconcileKoolnaWith(c client.Client, name string) error {
	reconciler := &KoolnaReconciler{
		Client:              c,
		Scheme:              c.Scheme(),
		GitCloneImage:       testGitCloneImage,
		SessionManagerImage: testSessionManagerImage,
	}
	_, err := reconciler.Reconcile(ctx, reconcile.Request{
		NamespacedName: types.NamespacedName{Name: name, Namespace: "default"},
	})
	return err
}

// createOwnershipKoolna creates the Koolna and registers its cleanup.
func createOwnershipKoolna(koolna *koolnav1alpha1.Koolna) {
	GinkgoHelper()
	Expect(k8sClient.Create(ctx, koolna)).To(Succeed())
	DeferCleanup(cleanupKoolna, koolna.Name, koolna.Namespace)
}

func deletePVC(name, namespace string) {
	GinkgoHelper()
	err := k8sClient.Delete(ctx, &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
	})
	Expect(client.IgnoreNotFound(err)).To(Succeed(), "%s/%s", namespace, name)
}

func createPVC(name, namespace string, owners []metav1.OwnerReference) *corev1.PersistentVolumeClaim {
	GinkgoHelper()
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, OwnerReferences: owners},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")},
			},
		},
	}
	Expect(k8sClient.Create(ctx, pvc)).To(Succeed())
	return pvc
}

func getPVC(name, namespace string) *corev1.PersistentVolumeClaim {
	GinkgoHelper()
	pvc := &corev1.PersistentVolumeClaim{}
	Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, pvc)).To(Succeed())
	return pvc
}

// lookalikeOwners resemble the Koolna but are not it: same name with another
// kind, and same kind with a name that only shares the prefix.
func lookalikeOwners(name string) []metav1.OwnerReference {
	return []metav1.OwnerReference{
		{APIVersion: "v1", Kind: "ConfigMap", Name: name, UID: "11111111-1111-1111-1111-111111111111"},
		{
			APIVersion: koolnav1alpha1.GroupVersion.String(),
			Kind:       "Koolna",
			Name:       name + "-2",
			UID:        "22222222-2222-2222-2222-222222222222",
		},
	}
}

func isController(ref metav1.OwnerReference) bool {
	return ref.Controller != nil && *ref.Controller
}

// foreignController is an owner list whose controller is not the Koolna.
func foreignController(name string) []metav1.OwnerReference {
	owners := lookalikeOwners(name)
	controller := true
	owners[0].Controller = &controller
	return owners
}

// withKoolnaOwner puts a reference to the Koolna in the middle of the unrelated
// owners. It is the controller reference older operator versions set, unless an
// unrelated owner already is the controller.
func withKoolnaOwner(koolna *koolnav1alpha1.Koolna, unrelated []metav1.OwnerReference) []metav1.OwnerReference {
	GinkgoHelper()
	holder := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: koolna.Namespace}}
	if slices.ContainsFunc(unrelated, isController) {
		Expect(controllerutil.SetOwnerReference(koolna, holder, k8sClient.Scheme())).To(Succeed())
	} else {
		Expect(controllerutil.SetControllerReference(koolna, holder, k8sClient.Scheme())).To(Succeed())
	}
	return slices.Insert(slices.Clone(unrelated), len(unrelated)/2, holder.OwnerReferences...)
}

// clientFailingOn returns a client whose given operation fails for one object
// name. PVC names carry a suffix, so no other kind is affected.
func clientFailingOn(operation, name string) client.Client {
	GinkgoHelper()
	base, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	fail := func(op, objectName string) error {
		if op == operation && objectName == name {
			return fmt.Errorf("injected %s failure", op)
		}
		return nil
	}
	return interceptor.NewClient(base, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if err := fail("read", key.Name); err != nil {
				return err
			}
			return c.Get(ctx, key, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if err := fail("write", obj.GetName()); err != nil {
				return err
			}
			return c.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if err := fail("write", obj.GetName()); err != nil {
				return err
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if err := fail("delete", obj.GetName()); err != nil {
				return err
			}
			return c.Delete(ctx, obj, opts...)
		},
	})
}

// storedBeforeMarkers returns a client that reads the Koolna with a spec that
// admission now rejects. Like an API server with validation ratcheting, it
// accepts an update that leaves the invalid spec unchanged.
func storedBeforeMarkers(mutate func(*koolnav1alpha1.KoolnaSpec)) client.Client {
	GinkgoHelper()
	base, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	return interceptor.NewClient(base, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if err := c.Get(ctx, key, obj, opts...); err != nil {
				return err
			}
			if koolna, ok := obj.(*koolnav1alpha1.Koolna); ok {
				mutate(&koolna.Spec)
			}
			return nil
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			koolna, ok := obj.(*koolnav1alpha1.Koolna)
			if !ok {
				return c.Update(ctx, obj, opts...)
			}
			stored := &koolnav1alpha1.Koolna{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(koolna), stored); err != nil {
				return err
			}
			simulated := stored.Spec.DeepCopy()
			mutate(simulated)
			Expect(equality.Semantic.DeepEqual(&koolna.Spec, simulated)).To(BeTrue(),
				"update must not change the stored spec: got %+v, want %+v", koolna.Spec, *simulated)

			outgoing := koolna.DeepCopy()
			outgoing.Spec = stored.Spec
			if err := c.Update(ctx, outgoing, opts...); err != nil {
				return err
			}
			outgoing.DeepCopyInto(koolna)
			mutate(&koolna.Spec)
			return nil
		},
	})
}

// envtest runs no garbage collector, so a PVC that Kubernetes would delete
// together with its Koolna survives here. Assert on ownerReferences instead.
var _ = Describe("Koolna PVC creation", func() {
	It("should create workspace and cache PVCs without owner references", func() {
		const resourceName = "test-pvc-unowned"
		createOwnershipKoolna(newOwnershipKoolna(resourceName))
		Expect(reconcileKoolnaWith(k8sClient, resourceName)).To(Succeed())

		for _, suffix := range ownedPVCSuffixes {
			Expect(getPVC(resourceName+suffix, "default").OwnerReferences).To(BeEmpty(), suffix)
		}
	})

	It("should keep the Koolna as controller of its Pod and Service", func() {
		const resourceName = "test-pod-svc-owned"
		koolna := newOwnershipKoolna(resourceName)
		createOwnershipKoolna(koolna)
		Expect(reconcileKoolnaWith(k8sClient, resourceName)).To(Succeed())

		key := types.NamespacedName{Name: resourceName, Namespace: "default"}
		for _, child := range []client.Object{&corev1.Pod{}, &corev1.Service{}} {
			Expect(k8sClient.Get(ctx, key, child)).To(Succeed())
			Expect(child.GetOwnerReferences()).To(HaveLen(1), "%T", child)
			Expect(metav1.IsControlledBy(child, koolna)).To(BeTrue(), "%T", child)
		}
	})

	It("should not create PVCs when the spec fails validation", func() {
		const resourceName = "test-invalid-no-pvc"
		koolna := newOwnershipKoolna(resourceName)
		createOwnershipKoolna(koolna)
		storedClient := storedBeforeMarkers(func(spec *koolnav1alpha1.KoolnaSpec) { spec.Branch = "main; rm -rf /" })
		Expect(reconcileKoolnaWith(storedClient, resourceName)).To(MatchError(ContainSubstring("invalid branch")))

		for _, suffix := range ownedPVCSuffixes {
			err := k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + suffix,
				Namespace: "default",
			}, &corev1.PersistentVolumeClaim{})
			Expect(errors.IsNotFound(err)).To(BeTrue(), suffix)
		}
	})

	It("should grant the operator permission to update PVCs", func() {
		data, err := os.ReadFile(filepath.Join("..", "..", "config", "rbac", "role.yaml"))
		Expect(err).NotTo(HaveOccurred())
		role := &rbacv1.ClusterRole{}
		Expect(yaml.Unmarshal(data, role)).To(Succeed())

		var verbs []string
		for _, rule := range role.Rules {
			if slices.Contains(rule.APIGroups, "") && slices.Contains(rule.Resources, "persistentvolumeclaims") {
				verbs = append(verbs, rule.Verbs...)
			}
		}
		Expect(verbs).To(ContainElement("update"))
	})
})

type legacyPVCCase struct {
	name         string
	unrelated    []metav1.OwnerReference
	hasFinalizer bool
	suspended    bool
	invalidRepo  bool
	policy       koolnav1alpha1.DeletionPolicy
}

var _ = Describe("Koolna legacy PVC owner references", func() {
	DescribeTable("should strip only the Koolna owner reference from existing PVCs",
		func(tc legacyPVCCase) {
			koolna := newOwnershipKoolna(tc.name)
			koolna.Spec.Suspended = tc.suspended
			if tc.hasFinalizer {
				koolna.Finalizers = []string{finalizerName}
			}
			reconcileClient := k8sClient
			if tc.invalidRepo {
				reconcileClient = storedBeforeMarkers(func(spec *koolnav1alpha1.KoolnaSpec) {
					spec.Repo = "invalid repo$(evil)"
				})
			}
			createOwnershipKoolna(koolna)

			legacyUIDs := map[string]types.UID{}
			for _, suffix := range ownedPVCSuffixes {
				pvc := createPVC(tc.name+suffix, "default", withKoolnaOwner(koolna, tc.unrelated))
				Expect(pvc.OwnerReferences).To(HaveLen(len(tc.unrelated)+1), suffix)
				legacyUIDs[suffix] = pvc.UID
			}

			err := reconcileKoolnaWith(reconcileClient, tc.name)
			if tc.invalidRepo {
				Expect(err).To(MatchError(ContainSubstring("invalid repo")))
			} else {
				Expect(err).NotTo(HaveOccurred())
			}

			for _, suffix := range ownedPVCSuffixes {
				pvc := getPVC(tc.name+suffix, "default")
				Expect(pvc.OwnerReferences).To(ConsistOf(tc.unrelated), suffix)
				Expect(pvc.UID).To(Equal(legacyUIDs[suffix]), "%s must not be recreated", suffix)
				Expect(pvc.DeletionTimestamp).To(BeNil(), suffix)
			}
		},
		Entry("when the Koolna is the only owner", legacyPVCCase{name: "test-legacy-sole"}),
		Entry("when the Koolna already has the finalizer",
			legacyPVCCase{name: "test-legacy-finalizer", hasFinalizer: true}),
		Entry("when the PVCs have other owners", legacyPVCCase{
			name: "test-legacy-shared", hasFinalizer: true, unrelated: lookalikeOwners("test-legacy-shared"),
		}),
		Entry("when another object is the controller", legacyPVCCase{
			name: "test-legacy-foreign", hasFinalizer: true, unrelated: foreignController("test-legacy-foreign"),
		}),
		Entry("when the Koolna is suspended", legacyPVCCase{
			name: "test-legacy-suspended", hasFinalizer: true, suspended: true,
			unrelated: lookalikeOwners("test-legacy-suspended"),
		}),
		Entry("when the spec fails validation and the Koolna is the only owner",
			legacyPVCCase{name: "test-legacy-invalid-sole", invalidRepo: true}),
		Entry("when the spec fails validation and the PVCs have other owners", legacyPVCCase{
			name: "test-legacy-invalid-shared", hasFinalizer: true, invalidRepo: true,
			unrelated: lookalikeOwners("test-legacy-invalid-shared"),
		}),
	)

	DescribeTable("should release only the Koolna owner reference when a Retain Koolna is deleted",
		func(tc legacyPVCCase) {
			koolna := newOwnershipKoolna(tc.name)
			koolna.Spec.DeletionPolicy = cmp.Or(tc.policy, koolnav1alpha1.DeletionPolicyRetain)
			createOwnershipKoolna(koolna)
			Expect(reconcileKoolnaWith(k8sClient, tc.name)).To(Succeed())

			key := client.ObjectKeyFromObject(koolna)
			if tc.suspended {
				Expect(k8sClient.Get(ctx, key, koolna)).To(Succeed())
				koolna.Spec.Suspended = true
				Expect(k8sClient.Update(ctx, koolna)).To(Succeed())
			}

			By("Putting the legacy owner reference back on both PVCs")
			for _, suffix := range ownedPVCSuffixes {
				pvc := getPVC(tc.name+suffix, "default")
				pvc.OwnerReferences = withKoolnaOwner(koolna, tc.unrelated)
				Expect(k8sClient.Update(ctx, pvc)).To(Succeed())
				Expect(pvc.OwnerReferences).To(HaveLen(len(tc.unrelated)+1), suffix)
			}

			By("Deleting the Koolna resource")
			Expect(k8sClient.Delete(ctx, koolna)).To(Succeed())
			Expect(reconcileKoolnaWith(k8sClient, tc.name)).To(Succeed())

			By("Checking the Koolna is gone and both PVCs are released")
			err := k8sClient.Get(ctx, key, &koolnav1alpha1.Koolna{})
			Expect(errors.IsNotFound(err)).To(BeTrue())
			for _, suffix := range ownedPVCSuffixes {
				pvc := getPVC(tc.name+suffix, "default")
				Expect(pvc.OwnerReferences).To(ConsistOf(tc.unrelated), suffix)
				Expect(pvc.DeletionTimestamp).To(BeNil(), suffix)
			}
		},
		Entry("when the Koolna is the only owner", legacyPVCCase{name: "test-retain-sole"}),
		Entry("when the PVCs have other owners", legacyPVCCase{
			name: "test-retain-shared", unrelated: lookalikeOwners("test-retain-shared"),
		}),
		Entry("when the Koolna is suspended", legacyPVCCase{
			name: "test-retain-suspended", suspended: true, unrelated: lookalikeOwners("test-retain-suspended"),
		}),
		Entry("when deletionPolicy is an unknown value",
			legacyPVCCase{name: "test-retain-unknown", policy: "retain"}),
	)
})

var _ = Describe("Koolna PVC deletion", func() {
	DescribeTable("should delete both of its PVCs and no others",
		func(resourceName string, policy koolnav1alpha1.DeletionPolicy) {
			otherNamespace := resourceName + "-ns"
			Expect(k8sClient.Create(ctx, &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{Name: otherNamespace},
			})).To(Succeed())
			var bystanders []*corev1.PersistentVolumeClaim
			for _, suffix := range ownedPVCSuffixes {
				bystanders = append(bystanders,
					createPVC(resourceName+"-2"+suffix, "default", nil),
					createPVC(resourceName+suffix, otherNamespace, nil))
			}
			DeferCleanup(func() {
				for _, pvc := range bystanders {
					deletePVC(pvc.Name, pvc.Namespace)
				}
			})

			koolna := newOwnershipKoolna(resourceName)
			koolna.Spec.DeletionPolicy = policy
			createOwnershipKoolna(koolna)
			Expect(koolna.Spec.DeletionPolicy).To(Equal(policy))
			Expect(reconcileKoolnaWith(k8sClient, resourceName)).To(Succeed())
			for _, suffix := range ownedPVCSuffixes {
				Expect(getPVC(resourceName+suffix, "default").DeletionTimestamp).To(BeNil(), suffix)
			}

			Expect(k8sClient.Delete(ctx, koolna)).To(Succeed())
			Expect(reconcileKoolnaWith(k8sClient, resourceName)).To(Succeed())

			for _, suffix := range ownedPVCSuffixes {
				pvc := &corev1.PersistentVolumeClaim{}
				err := k8sClient.Get(ctx, types.NamespacedName{Name: resourceName + suffix, Namespace: "default"}, pvc)
				Expect(client.IgnoreNotFound(err)).To(Succeed())
				Expect(errors.IsNotFound(err) || pvc.DeletionTimestamp != nil).To(BeTrue(), suffix)
			}
			for _, pvc := range bystanders {
				Expect(getPVC(pvc.Name, pvc.Namespace).DeletionTimestamp).To(BeNil(), "%s/%s", pvc.Namespace, pvc.Name)
			}
		},
		Entry("when deletionPolicy is Delete", "test-scope-delete", koolnav1alpha1.DeletionPolicyDelete),
		Entry("when deletionPolicy is empty", "test-scope-empty", koolnav1alpha1.DeletionPolicy("")),
	)

	DescribeTable("should finish deletion when a PVC is already gone at delete time",
		func(resourceName, goneSuffix, otherSuffix string) {
			koolna := newOwnershipKoolna(resourceName)
			koolna.Spec.DeletionPolicy = koolnav1alpha1.DeletionPolicyDelete
			createOwnershipKoolna(koolna)
			Expect(reconcileKoolnaWith(k8sClient, resourceName)).To(Succeed())
			Expect(k8sClient.Delete(ctx, koolna)).To(Succeed())

			base, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
			Expect(err).NotTo(HaveOccurred())
			injected := false
			goneClient := interceptor.NewClient(base, interceptor.Funcs{
				Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
					if obj.GetName() == resourceName+goneSuffix {
						injected = true
						return errors.NewNotFound(corev1.Resource("persistentvolumeclaims"), obj.GetName())
					}
					return c.Delete(ctx, obj, opts...)
				},
			})

			Expect(reconcileKoolnaWith(goneClient, resourceName)).To(Succeed())
			Expect(injected).To(BeTrue())

			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(koolna), &koolnav1alpha1.Koolna{})
			Expect(errors.IsNotFound(err)).To(BeTrue())
			other := &corev1.PersistentVolumeClaim{}
			err = k8sClient.Get(ctx, types.NamespacedName{Name: resourceName + otherSuffix, Namespace: "default"}, other)
			Expect(client.IgnoreNotFound(err)).To(Succeed())
			Expect(errors.IsNotFound(err) || other.DeletionTimestamp != nil).To(BeTrue(), otherSuffix)
		},
		Entry("for the workspace PVC", "test-gone-ws", "-workspace", "-cache"),
		Entry("for the cache PVC", "test-gone-cache", "-cache", "-workspace"),
	)

	It("should delete PVCs that Get does not see yet", func() {
		const resourceName = "test-unseen-pvc"
		koolna := newOwnershipKoolna(resourceName)
		koolna.Spec.DeletionPolicy = koolnav1alpha1.DeletionPolicyDelete
		createOwnershipKoolna(koolna)
		Expect(reconcileKoolnaWith(k8sClient, resourceName)).To(Succeed())
		Expect(k8sClient.Delete(ctx, koolna)).To(Succeed())

		base, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		var deleted []string
		staleClient := interceptor.NewClient(base, interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, isPVC := obj.(*corev1.PersistentVolumeClaim); isPVC {
					return errors.NewNotFound(corev1.Resource("persistentvolumeclaims"), key.Name)
				}
				return c.Get(ctx, key, obj, opts...)
			},
			Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
				deleted = append(deleted, obj.GetName())
				return c.Delete(ctx, obj, opts...)
			},
		})

		Expect(reconcileKoolnaWith(staleClient, resourceName)).To(Succeed())
		Expect(deleted).To(ContainElements(resourceName+"-workspace", resourceName+"-cache"))
	})

	DescribeTable("should return the error and keep the finalizer when a PVC operation fails",
		func(resourceName string, policy koolnav1alpha1.DeletionPolicy, operation, failingSuffix string) {
			koolna := newOwnershipKoolna(resourceName)
			koolna.Spec.DeletionPolicy = policy
			koolna.Finalizers = []string{finalizerName}
			createOwnershipKoolna(koolna)
			for _, suffix := range ownedPVCSuffixes {
				createPVC(resourceName+suffix, "default", withKoolnaOwner(koolna, nil))
			}
			Expect(k8sClient.Delete(ctx, koolna)).To(Succeed())

			err := reconcileKoolnaWith(clientFailingOn(operation, resourceName+failingSuffix), resourceName)
			Expect(err).To(MatchError(ContainSubstring("injected " + operation + " failure")))

			remaining := &koolnav1alpha1.Koolna{}
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(koolna), remaining)).To(Succeed())
			Expect(remaining.Finalizers).To(ContainElement(finalizerName))
		},
		Entry("releasing the workspace PVC under Retain",
			"test-fail-write-ws", koolnav1alpha1.DeletionPolicyRetain, "write", "-workspace"),
		Entry("releasing the cache PVC under Retain",
			"test-fail-write-cache", koolnav1alpha1.DeletionPolicyRetain, "write", "-cache"),
		Entry("reading the workspace PVC under Retain",
			"test-fail-read-ws", koolnav1alpha1.DeletionPolicyRetain, "read", "-workspace"),
		Entry("reading the cache PVC under Retain",
			"test-fail-read-cache", koolnav1alpha1.DeletionPolicyRetain, "read", "-cache"),
		Entry("deleting the workspace PVC under Delete",
			"test-fail-delete-ws", koolnav1alpha1.DeletionPolicyDelete, "delete", "-workspace"),
		Entry("deleting the cache PVC under an empty policy",
			"test-fail-delete-cache", koolnav1alpha1.DeletionPolicy(""), "delete", "-cache"),
	)
})
