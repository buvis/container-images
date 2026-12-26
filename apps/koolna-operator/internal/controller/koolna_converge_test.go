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
	"context"
	"errors"
	"slices"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
	"github.com/buvis/koolna-operator/internal/podspec"
)

const (
	convergeHashKey   = "koolna.buvis.net/pod-input-hash"
	convergeImageOne  = "ghcr.io/buvis/koolna-base:v1"
	convergeImageTwo  = "ghcr.io/buvis/koolna-base:v10"
	convergeFinalizer = "koolna.buvis.net/test-hold"
	convergeKeyOne    = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest user@host"
	convergeKeyTwo    = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest user@host2"
)

var errConvergeDelete = errors.New("injected pod delete failure")

// podCallRecorder counts pod writes sent to the API server and can fail pod deletes.
// creates counts real creates only; dry-run creates are collected in dryRuns.
type podCallRecorder struct {
	client.Client
	deletes   int
	creates   int
	deleteErr error

	dryRuns      []*corev1.Pod
	dryRunErr    error
	beforeDelete func() // runs once, ahead of the first pod Delete
	deleteUIDs   []types.UID
}

func (r *podCallRecorder) Delete(ctx context.Context, obj client.Object, opts ...client.DeleteOption) error {
	if _, ok := obj.(*corev1.Pod); ok {
		r.deletes++
		if p := (&client.DeleteOptions{}).ApplyOptions(opts).Preconditions; p != nil && p.UID != nil {
			r.deleteUIDs = append(r.deleteUIDs, *p.UID)
		}
		if hook := r.beforeDelete; hook != nil {
			r.beforeDelete = nil
			hook()
		}
		if r.deleteErr != nil {
			return r.deleteErr
		}
	}
	return r.Client.Delete(ctx, obj, opts...)
}

func (r *podCallRecorder) DeleteAllOf(ctx context.Context, obj client.Object, opts ...client.DeleteAllOfOption) error {
	if _, ok := obj.(*corev1.Pod); ok {
		r.deletes++
		if r.deleteErr != nil {
			return r.deleteErr
		}
	}
	return r.Client.DeleteAllOf(ctx, obj, opts...)
}

func (r *podCallRecorder) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	if pod, ok := obj.(*corev1.Pod); ok {
		dryRun := (&client.CreateOptions{}).ApplyOptions(opts).DryRun
		if !slices.Contains(dryRun, metav1.DryRunAll) {
			r.creates++
		} else {
			r.dryRuns = append(r.dryRuns, pod.DeepCopy())
			if r.dryRunErr != nil {
				return r.dryRunErr
			}
		}
	}
	return r.Client.Create(ctx, obj, opts...)
}

func convergeReconciler(c client.Client) *KoolnaReconciler {
	return &KoolnaReconciler{
		Client:              c,
		Scheme:              k8sClient.Scheme(),
		GitCloneImage:       testGitCloneImage,
		SessionManagerImage: testSessionManagerImage,
	}
}

func convergeKey(name string) types.NamespacedName {
	return types.NamespacedName{Name: name, Namespace: "default"}
}

func convergeRun(r *KoolnaReconciler, name string) error {
	_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: convergeKey(name)})
	return err
}

func convergeReconcile(name string) {
	GinkgoHelper()
	Expect(convergeRun(convergeReconciler(k8sClient), name)).To(Succeed())
}

func convergePod(name string) *corev1.Pod {
	GinkgoHelper()
	pod := &corev1.Pod{}
	Expect(k8sClient.Get(ctx, convergeKey(name), pod)).To(Succeed())
	return pod
}

// convergeStart creates a Koolna, reconciles it once and returns the resulting pod.
func convergeStart(name, sshKey string) *corev1.Pod {
	GinkgoHelper()
	koolna := &koolnav1alpha1.Koolna{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: koolnav1alpha1.KoolnaSpec{
			Repo:         "https://github.com/owner/repo",
			Branch:       "main",
			Image:        convergeImageOne,
			Storage:      resource.MustParse("1Gi"),
			SSHPublicKey: sshKey,
		},
	}
	Expect(k8sClient.Create(ctx, koolna)).To(Succeed())
	convergeReconcile(name)
	return convergePod(name)
}

func convergeEdit(name string, edit func(*koolnav1alpha1.KoolnaSpec)) {
	GinkgoHelper()
	koolna := &koolnav1alpha1.Koolna{}
	Expect(k8sClient.Get(ctx, convergeKey(name), koolna)).To(Succeed())
	edit(&koolna.Spec)
	Expect(k8sClient.Update(ctx, koolna)).To(Succeed())
}

func convergeExpectedHash(name string) string {
	GinkgoHelper()
	koolna := &koolnav1alpha1.Koolna{}
	Expect(k8sClient.Get(ctx, convergeKey(name), koolna)).To(Succeed())
	return podInputHash(koolna)
}

func convergeExpectNoPod(name string) {
	GinkgoHelper()
	err := k8sClient.Get(ctx, convergeKey(name), &corev1.Pod{})
	Expect(apierrors.IsNotFound(err)).To(BeTrue(), "expected no pod, got err=%v", err)
}

func convergeExpectGoneOrTerminating(name string, old types.UID) {
	GinkgoHelper()
	pod := &corev1.Pod{}
	err := k8sClient.Get(ctx, convergeKey(name), pod)
	if apierrors.IsNotFound(err) {
		return
	}
	Expect(err).NotTo(HaveOccurred())
	Expect(pod.UID).To(Equal(old), "no replacement may be created in the deleting reconcile")
	Expect(pod.DeletionTimestamp).NotTo(BeNil())
}

// convergeReplace runs the two reconciles of a drift replacement and returns the new pod.
func convergeReplace(name string, old *corev1.Pod) *corev1.Pod {
	GinkgoHelper()
	return convergeReplaceWith(convergeReconciler(k8sClient), name, old)
}

func convergeReplaceWith(r *KoolnaReconciler, name string, old *corev1.Pod) *corev1.Pod {
	GinkgoHelper()
	Expect(convergeRun(r, name)).To(Succeed())
	convergeExpectGoneOrTerminating(name, old.UID)
	Expect(convergeRun(r, name)).To(Succeed())
	pod := convergePod(name)
	Expect(pod.UID).NotTo(Equal(old.UID))
	Expect(pod.DeletionTimestamp).To(BeNil())
	Expect(pod.Annotations).To(HaveKeyWithValue(convergeHashKey, convergeExpectedHash(name)))
	return pod
}

func convergePVCs(name string) []corev1.PersistentVolumeClaim {
	GinkgoHelper()
	claims := make([]corev1.PersistentVolumeClaim, 0, 2)
	for _, suffix := range []string{"-workspace", "-cache"} {
		pvc := &corev1.PersistentVolumeClaim{}
		Expect(k8sClient.Get(ctx, convergeKey(name+suffix), pvc)).To(Succeed())
		claims = append(claims, *pvc)
	}
	return claims
}

var _ = Describe("Koolna pod convergence on image drift", func() {
	const name = "converge-image"

	AfterEach(func() {
		cleanupKoolna(name, "default")
	})

	It("annotates a new pod with the hash of its inputs", func() {
		pod := convergeStart(name, "")

		Expect(podInputHashAnnotation).To(Equal(convergeHashKey))
		Expect(pod.Annotations).To(HaveKeyWithValue(convergeHashKey, convergeExpectedHash(name)))
		Expect(pod.Annotations[convergeHashKey]).NotTo(BeEmpty())
	})

	It("replaces the pod over two reconciles when the image is edited, leaving PVCs alone", func() {
		// Own name: envtest keeps deleted PVCs Terminating, so earlier specs' claims would leak in.
		const name = "converge-image-claims"
		DeferCleanup(cleanupKoolna, name, "default")
		old := convergeStart(name, "")
		claims := convergePVCs(name)

		convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageTwo })
		pod := convergeReplace(name, old)

		Expect(pod.Spec.Containers[0].Image).To(Equal(convergeImageTwo))
		Expect(pod.Annotations[convergeHashKey]).NotTo(Equal(old.Annotations[convergeHashKey]))
		for i, after := range convergePVCs(name) {
			Expect(after.UID).To(Equal(claims[i].UID))
			Expect(after.DeletionTimestamp).To(BeNil())
			Expect(after.Spec).To(Equal(claims[i].Spec))
		}
	})

	It("a new default image does not restart a running pod", func() {
		newGitClone := "ghcr.io/buvis/koolna-git-clone:next@sha256:" + strings.Repeat("b", 64)
		newSessionManager := "ghcr.io/buvis/koolna-session-manager:next@sha256:" + strings.Repeat("c", 64)
		old := convergeStart(name, "")
		Expect(old.Spec.InitContainers).To(ContainElement(HaveField("Image", testGitCloneImage)))
		recorder := &podCallRecorder{Client: k8sClient}
		r := convergeReconciler(recorder)
		r.GitCloneImage, r.SessionManagerImage = newGitClone, newSessionManager

		Expect(convergeRun(r, name)).To(Succeed())
		Expect(convergeRun(r, name)).To(Succeed())

		kept := convergePod(name)
		Expect(kept.UID).To(Equal(old.UID))
		Expect(kept.DeletionTimestamp).To(BeNil())
		Expect(kept.Spec.Containers[1].Image).To(Equal(testSessionManagerImage))
		Expect(recorder.deletes).To(BeZero())
		Expect(recorder.creates).To(BeZero())

		convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageTwo })
		pod := convergeReplaceWith(r, name, old)

		Expect(pod.Spec.InitContainers).To(ContainElement(HaveField("Image", newGitClone)))
		Expect(pod.Spec.InitContainers).NotTo(ContainElement(HaveField("Image", testGitCloneImage)))
		Expect(pod.Spec.Containers[1].Image).To(Equal(newSessionManager))
	})

	It("an edit of spec.images.sessionManager restarts the pod", func() {
		override := "ghcr.io/buvis/koolna-session-manager:next@sha256:" + strings.Repeat("d", 64)
		old := convergeStart(name, "")

		convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) {
			s.Images = &koolnav1alpha1.KoolnaImages{SessionManager: &override}
		})
		pod := convergeReplace(name, old)

		Expect(pod.Spec.Containers[1].Image).To(Equal(override))
		Expect(pod.Spec.InitContainers).To(ContainElement(HaveField("Image", testGitCloneImage)))
		Expect(pod.Annotations[convergeHashKey]).NotTo(Equal(old.Annotations[convergeHashKey]))
	})

	It("surfaces a failed delete of a drifted pod and creates nothing", func() {
		old := convergeStart(name, "")
		convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageTwo })
		recorder := &podCallRecorder{Client: k8sClient, deleteErr: errConvergeDelete}

		err := convergeRun(convergeReconciler(recorder), name)

		Expect(err).To(MatchError(ContainSubstring(errConvergeDelete.Error())))
		Expect(recorder.creates).To(BeZero())
		Expect(convergePod(name).UID).To(Equal(old.UID))
	})
})

var _ = Describe("Koolna pod convergence with a matching hash", func() {
	const name = "converge-unchanged"

	AfterEach(func() {
		cleanupKoolna(name, "default")
	})

	DescribeTable("keeps the same pod across repeated reconciles",
		func(sshKey string) {
			old := convergeStart(name, sshKey)
			recorder := &podCallRecorder{Client: k8sClient}
			r := convergeReconciler(recorder)

			Expect(convergeRun(r, name)).To(Succeed())
			Expect(convergeRun(r, name)).To(Succeed())

			Expect(convergePod(name).UID).To(Equal(old.UID))
			Expect(recorder.deletes).To(BeZero())
			Expect(recorder.creates).To(BeZero())
		},
		Entry("without an SSH key", ""),
		Entry("with an SSH key", convergeKeyOne),
	)
})

var _ = Describe("Koolna pod convergence with a tampered hash annotation", func() {
	const name = "converge-annotation"

	AfterEach(func() {
		cleanupKoolna(name, "default")
	})

	startTampered := func(tamper func(annotations map[string]string, hash string)) *corev1.Pod {
		GinkgoHelper()
		pod := convergeStart(name, "")
		hash := pod.Annotations[convergeHashKey]
		Expect(hash).NotTo(BeEmpty())
		tamper(pod.Annotations, hash)
		Expect(k8sClient.Update(ctx, pod)).To(Succeed())
		return pod
	}

	DescribeTable("replaces a pod whose annotation does not match exactly",
		func(tamper func(annotations map[string]string, hash string)) {
			convergeReplace(name, startTampered(tamper))
		},
		Entry("value is a prefix of the hash", func(a map[string]string, hash string) {
			a[convergeHashKey] = hash[:len(hash)-1]
		}),
		Entry("value extends the hash", func(a map[string]string, hash string) {
			a[convergeHashKey] = hash + "0"
		}),
	)

	DescribeTable("adopts a pod whose annotation is absent or empty",
		func(tamper func(annotations map[string]string, hash string)) {
			convergeExpectAdopted(name, startTampered(tamper))
		},
		Entry("annotation removed", func(a map[string]string, _ string) {
			delete(a, convergeHashKey)
		}),
		Entry("annotation empty", func(a map[string]string, _ string) {
			a[convergeHashKey] = ""
		}),
		Entry("hash stored under a look-alike key", func(a map[string]string, hash string) {
			delete(a, convergeHashKey)
			a[convergeHashKey+"-old"] = hash
		}),
	)
})

var _ = Describe("Koolna pod convergence while suspended", func() {
	const name = "converge-suspended"

	AfterEach(func() {
		cleanupKoolna(name, "default")
	})

	It("deletes a drifted pod and does not recreate it", func() {
		old := convergeStart(name, "")
		claims := convergePVCs(name)
		convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) {
			s.Image = convergeImageTwo
			s.Suspended = true
		})
		recorder := &podCallRecorder{Client: k8sClient}
		r := convergeReconciler(recorder)

		Expect(convergeRun(r, name)).To(Succeed())
		convergeExpectGoneOrTerminating(name, old.UID)
		Expect(convergeRun(r, name)).To(Succeed())

		convergeExpectNoPod(name)
		Expect(recorder.creates).To(BeZero())
		for i, after := range convergePVCs(name) {
			Expect(after.UID).To(Equal(claims[i].UID))
			Expect(after.DeletionTimestamp).To(BeNil())
		}
	})
})

var _ = Describe("Koolna pod convergence with a terminating pod", func() {
	const name = "converge-terminating"

	releasePod := func() {
		GinkgoHelper()
		pod := &corev1.Pod{}
		err := k8sClient.Get(ctx, convergeKey(name), pod)
		if apierrors.IsNotFound(err) {
			return
		}
		Expect(err).NotTo(HaveOccurred())
		pod.Finalizers = nil
		Expect(client.IgnoreNotFound(k8sClient.Update(ctx, pod))).To(Succeed())
	}

	AfterEach(func() {
		releasePod()
		cleanupKoolna(name, "default")
	})

	It("neither deletes it again nor replaces it until it is gone", func() {
		old := convergeStart(name, "")
		old.Finalizers = []string{convergeFinalizer}
		Expect(k8sClient.Update(ctx, old)).To(Succeed())
		convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageTwo })
		recorder := &podCallRecorder{Client: k8sClient}
		r := convergeReconciler(recorder)

		Expect(convergeRun(r, name)).To(Succeed())
		Expect(recorder.deletes).To(Equal(1))
		Expect(convergePod(name).DeletionTimestamp).NotTo(BeNil())

		Expect(convergeRun(r, name)).To(Succeed())
		Expect(convergeRun(r, name)).To(Succeed())
		Expect(recorder.deletes).To(Equal(1))
		Expect(recorder.creates).To(BeZero())
		Expect(convergePod(name).UID).To(Equal(old.UID))

		releasePod()
		Expect(convergeRun(r, name)).To(Succeed())
		Expect(convergePod(name).UID).NotTo(Equal(old.UID))
		Expect(convergePod(name).Spec.Containers[0].Image).To(Equal(convergeImageTwo))
	})
})

var _ = Describe("Koolna pod convergence on SSH public key changes", func() {
	const name = "converge-ssh"

	AfterEach(func() {
		cleanupKoolna(name, "default")
	})

	expectSSHWiring := func(pod *corev1.Pod, present bool) {
		GinkgoHelper()
		var volumes, mounts []string
		for _, v := range pod.Spec.Volumes {
			volumes = append(volumes, v.Name)
		}
		for _, c := range pod.Spec.Containers {
			for _, m := range c.VolumeMounts {
				mounts = append(mounts, m.Name)
			}
		}
		if present {
			Expect(volumes).To(ContainElement(podspec.SSHPubkeyVolumeName))
			Expect(mounts).To(ContainElement(podspec.SSHPubkeyVolumeName))
			return
		}
		Expect(volumes).NotTo(ContainElement(podspec.SSHPubkeyVolumeName))
		Expect(mounts).NotTo(ContainElement(podspec.SSHPubkeyVolumeName))
	}

	DescribeTable("replaces the pod with matching volume and mount",
		func(before, after string) {
			old := convergeStart(name, before)
			expectSSHWiring(old, before != "")

			convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.SSHPublicKey = after })
			pod := convergeReplace(name, old)

			expectSSHWiring(pod, after != "")
			Expect(pod.Annotations[convergeHashKey]).NotTo(Equal(old.Annotations[convergeHashKey]))
		},
		Entry("when a key is added", "", convergeKeyOne),
		Entry("when the key is rotated", convergeKeyOne, convergeKeyTwo),
		Entry("when the key is cleared", convergeKeyOne, ""),
	)
})

const convergeNameLabel = "koolna.buvis.net/name"

func convergeService(name string) *corev1.Service {
	GinkgoHelper()
	svc := &corev1.Service{}
	Expect(k8sClient.Get(ctx, convergeKey(name), svc)).To(Succeed())
	return svc
}

// convergeStartService creates a Koolna and returns the Service of its first reconcile.
func convergeStartService(name string) *corev1.Service {
	GinkgoHelper()
	DeferCleanup(cleanupKoolna, name, "default")
	convergeStart(name, "")
	svc := convergeService(name)
	Expect(svc.Spec.Ports).To(HaveLen(2))
	Expect(svc.Spec.Ports).To(ContainElement(HaveField("Name", "ssh")))
	Expect(svc.Spec.ClusterIP).NotTo(BeEmpty())
	Expect(svc.Spec.Selector).NotTo(BeEmpty())
	Expect(svc.Labels).To(HaveKey(convergeNameLabel))
	return svc
}

// convergeExpectRestored drifts the Service, reconciles twice and checks convergence.
func convergeExpectRestored(name string, drift func(*corev1.Service)) {
	GinkgoHelper()
	want := convergeStartService(name)
	svc := want.DeepCopy()
	drift(svc)
	Expect(k8sClient.Update(ctx, svc)).To(Succeed())

	convergeReconcile(name)

	got := convergeService(name)
	Expect(got.UID).To(Equal(want.UID), "the Service must be updated, not replaced")
	Expect(got.Spec.Type).To(Equal(want.Spec.Type))
	Expect(got.Spec.Selector).To(Equal(want.Spec.Selector))
	Expect(got.Spec.Ports).To(ConsistOf(want.Spec.Ports))
	Expect(got.Spec.ClusterIP).To(Equal(want.Spec.ClusterIP))
	Expect(got.Labels).To(HaveKeyWithValue(convergeNameLabel, want.Labels[convergeNameLabel]))
	Expect(got.OwnerReferences).To(Equal(want.OwnerReferences))

	convergeReconcile(name)
	Expect(convergeService(name).ResourceVersion).To(Equal(got.ResourceVersion))
}

func convergeKeepPorts(svc *corev1.Service, keep func(corev1.ServicePort) bool) {
	var kept []corev1.ServicePort
	for _, p := range svc.Spec.Ports {
		if keep(p) {
			kept = append(kept, p)
		}
	}
	svc.Spec.Ports = kept
}

var _ = Describe("Koolna Service convergence", func() {
	DescribeTable("restores drifted ports and type",
		convergeExpectRestored,
		Entry("ssh port removed", "converge-svc-nossh", func(s *corev1.Service) {
			convergeKeepPorts(s, func(p corev1.ServicePort) bool { return p.Name != "ssh" })
		}),
		Entry("the other port removed", "converge-svc-onlyssh", func(s *corev1.Service) {
			convergeKeepPorts(s, func(p corev1.ServicePort) bool { return p.Name == "ssh" })
		}),
		Entry("first port renumbered", "converge-svc-first", func(s *corev1.Service) {
			s.Spec.Ports[0].Port = 12001
		}),
		Entry("last port renumbered", "converge-svc-last", func(s *corev1.Service) {
			s.Spec.Ports[1].Port = 12002
		}),
		Entry("extra port added", "converge-svc-extra", func(s *corev1.Service) {
			s.Spec.Ports = append(s.Spec.Ports, corev1.ServicePort{Name: "ssh-old", Port: 12003})
		}),
		Entry("type changed", "converge-svc-type", func(s *corev1.Service) {
			Expect(s.Spec.Type).NotTo(Equal(corev1.ServiceTypeNodePort))
			s.Spec.Type = corev1.ServiceTypeNodePort
		}),
	)

	DescribeTable("restores the selector and name label",
		convergeExpectRestored,
		Entry("corrupted values", "converge-svc-corrupt", func(s *corev1.Service) {
			for key, value := range s.Spec.Selector {
				s.Spec.Selector[key] = value + "-old"
			}
			s.Spec.Selector["extra"] = "stray"
			s.Labels[convergeNameLabel] += "-old"
		}),
		Entry("selector and labels emptied", "converge-svc-empty", func(s *corev1.Service) {
			s.Spec.Selector = nil
			s.Labels = nil
		}),
	)

	It("keeps unrelated labels while restoring the name label", func() {
		const name = "converge-svc-labels"
		svc := convergeStartService(name)
		value := svc.Labels[convergeNameLabel]
		delete(svc.Labels, convergeNameLabel)
		svc.Labels["team"] = testTeam
		svc.Labels[convergeNameLabel+"-old"] = "look-alike"
		Expect(k8sClient.Update(ctx, svc)).To(Succeed())

		convergeReconcile(name)

		labels := convergeService(name).Labels
		Expect(labels).To(HaveKeyWithValue(convergeNameLabel, value))
		Expect(labels).To(HaveKeyWithValue("team", testTeam))
		Expect(labels).To(HaveKeyWithValue(convergeNameLabel+"-old", "look-alike"))
	})

	It("leaves resourceVersion unchanged when nothing drifted", func() {
		const name = "converge-svc-steady"
		before := convergeStartService(name)

		convergeReconcile(name)

		Expect(convergeService(name).ResourceVersion).To(Equal(before.ResourceVersion))
	})
})

// convergeForeignService pre-creates a Koolna and a same-named Service with the given owners.
func convergeForeignService(name string, owners func(metav1.OwnerReference) []metav1.OwnerReference) *corev1.Service {
	GinkgoHelper()
	koolna := &koolnav1alpha1.Koolna{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: koolnav1alpha1.KoolnaSpec{
			Repo:    "https://github.com/owner/repo",
			Branch:  "main",
			Image:   convergeImageOne,
			Storage: resource.MustParse("1Gi"),
		},
	}
	Expect(k8sClient.Create(ctx, koolna)).To(Succeed())
	gvk, err := apiutil.GVKForObject(koolna, k8sClient.Scheme())
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient.Create(ctx, &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:            name,
			Namespace:       "default",
			OwnerReferences: owners(*metav1.NewControllerRef(koolna, gvk)),
		},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{"app": "someone-else"},
			Ports:    []corev1.ServicePort{{Name: "web", Port: 8081}, {Name: "metrics", Port: 9091}},
		},
	})).To(Succeed())
	return convergeService(name)
}

var _ = Describe("Koolna Service convergence with a foreign Service", func() {
	DescribeTable("rejects it and leaves it unchanged",
		func(name string, owners func(metav1.OwnerReference) []metav1.OwnerReference) {
			DeferCleanup(cleanupKoolna, name, "default")
			before := convergeForeignService(name, owners)

			err := convergeRun(convergeReconciler(k8sClient), name)

			Expect(err).To(MatchError(ContainSubstring("is not controlled by this Koolna")))
			after := convergeService(name)
			Expect(after.Spec.Selector).To(Equal(before.Spec.Selector))
			Expect(after.Spec.Ports).To(Equal(before.Spec.Ports))
			Expect(after.OwnerReferences).To(Equal(before.OwnerReferences))
		},
		Entry("without owner references", "converge-svc-orphan",
			func(metav1.OwnerReference) []metav1.OwnerReference { return nil }),
		Entry("controlled by a Koolna with a longer name", "converge-svc-other",
			func(ref metav1.OwnerReference) []metav1.OwnerReference {
				ref.Name += "-2"
				ref.UID = "11111111-1111-1111-1111-111111111111"
				return []metav1.OwnerReference{ref}
			}),
		Entry("controlled by an earlier Koolna of the same name", "converge-svc-stale",
			func(ref metav1.OwnerReference) []metav1.OwnerReference {
				ref.UID = "22222222-2222-2222-2222-222222222222"
				return []metav1.OwnerReference{ref}
			}),
		Entry("owned by this Koolna without the controller flag", "converge-svc-noctrl",
			func(ref metav1.OwnerReference) []metav1.OwnerReference {
				ref.Controller = nil
				return []metav1.OwnerReference{ref}
			}),
	)
})

// convergeSeedStatus writes an observed status, as a healthy earlier reconcile would have.
func convergeSeedStatus(name string, phase koolnav1alpha1.KoolnaPhase, podName, ip string) koolnav1alpha1.KoolnaStatus {
	GinkgoHelper()
	koolna := &koolnav1alpha1.Koolna{}
	Expect(k8sClient.Get(ctx, convergeKey(name), koolna)).To(Succeed())
	koolna.Status.Phase = phase
	koolna.Status.PodName = podName
	koolna.Status.IP = ip
	koolna.Status.LastError = "earlier trouble of " + podName
	koolna.Status.Conditions = []metav1.Condition{
		{Type: "Ready", Status: metav1.ConditionTrue, Reason: "Running", LastTransitionTime: metav1.Now()},
		{Type: "Bootstrapped", Status: metav1.ConditionTrue, Reason: "Bootstrapped", LastTransitionTime: metav1.Now()},
	}
	Expect(k8sClient.Status().Update(ctx, koolna)).To(Succeed())
	return convergeStatus(name)
}

func convergeStatus(name string) koolnav1alpha1.KoolnaStatus {
	GinkgoHelper()
	koolna := &koolnav1alpha1.Koolna{}
	Expect(k8sClient.Get(ctx, convergeKey(name), koolna)).To(Succeed())
	return koolna.Status
}

// convergeFailPodCreate reconciles with a client whose pod creates fail with injected.
func convergeFailPodCreate(name string, injected error) error {
	GinkgoHelper()
	base, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	attempts := 0
	failing := interceptor.NewClient(base, interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if _, ok := obj.(*corev1.Pod); ok {
				attempts++
				return injected
			}
			return c.Create(ctx, obj, opts...)
		},
	})
	result := convergeRun(convergeReconciler(failing), name)
	Expect(attempts).To(BeNumerically(">", 0), "the pod create failure was never injected")
	return result
}

// convergeSeeded creates a Koolna without a pod and gives it an observed status.
func convergeSeeded(name string, phase koolnav1alpha1.KoolnaPhase, podName, ip string) koolnav1alpha1.KoolnaStatus {
	GinkgoHelper()
	createOwnershipKoolna(newOwnershipKoolna(name))
	return convergeSeedStatus(name, phase, podName, ip)
}

var _ = Describe("Koolna status on a reconcile error", func() {
	pods := corev1.Resource("pods")

	DescribeTable("keeps the last observed status and returns a transient error",
		func(name string, phase koolnav1alpha1.KoolnaPhase, podName, ip string, injected error) {
			before := convergeSeeded(name, phase, podName, ip)

			err := convergeFailPodCreate(name, injected)

			Expect(err).To(MatchError(injected))
			after := convergeStatus(name)
			Expect(after.Phase).To(Equal(phase))
			Expect(after.PodName).To(Equal(podName))
			Expect(after.IP).To(Equal(ip))
			Expect(after).To(Equal(before))
		},
		Entry("on a conflict", "transient-conflict", koolnav1alpha1.KoolnaPhaseRunning, "pod-one", "10.0.0.1",
			apierrors.NewConflict(pods, "pod-one", errors.New("object has been modified"))),
		Entry("on a server timeout", "transient-servertimeout", koolnav1alpha1.KoolnaPhaseBootstrapping,
			"pod-two", "10.0.0.2", apierrors.NewServerTimeout(pods, "create", 1)),
		Entry("on too many requests", "transient-throttled", koolnav1alpha1.KoolnaPhaseRunning,
			"pod-three", "10.0.0.3", apierrors.NewTooManyRequests("slow down", 2)),
		Entry("on a timeout", "transient-timeout", koolnav1alpha1.KoolnaPhaseRunning,
			"pod-four", "10.0.0.4", apierrors.NewTimeoutError("took too long", 3)),
	)

	DescribeTable("marks the Koolna Failed on a terminal pod create error",
		func(name, message string, injected error) {
			convergeSeeded(name, koolnav1alpha1.KoolnaPhaseRunning, name+"-pod", "10.0.1.1")

			err := convergeFailPodCreate(name, injected)

			Expect(err).To(MatchError(injected))
			status := convergeStatus(name)
			Expect(status.Phase).To(Equal(koolnav1alpha1.KoolnaPhaseFailed))
			Expect(status.LastError).To(ContainSubstring(message))
		},
		Entry("when the pod is forbidden", "terminal-forbidden", "quota exhausted",
			apierrors.NewForbidden(pods, "terminal-forbidden", errors.New("quota exhausted"))),
		Entry("when a plain error only mentions a conflict", "terminal-lookalike", "conflict timeout",
			errors.New("conflict timeout")),
	)

	It("marks the Koolna Failed when a same-named Service is foreign", func() {
		const name = "terminal-foreign-svc"
		DeferCleanup(cleanupKoolna, name, "default")
		convergeForeignService(name, func(metav1.OwnerReference) []metav1.OwnerReference { return nil })
		convergeSeedStatus(name, koolnav1alpha1.KoolnaPhaseRunning, name+"-pod", "10.0.2.1")

		err := convergeRun(convergeReconciler(k8sClient), name)

		Expect(err).To(MatchError(ContainSubstring("is not controlled by this Koolna")))
		Expect(convergeStatus(name).Phase).To(Equal(koolnav1alpha1.KoolnaPhaseFailed))
	})
})
