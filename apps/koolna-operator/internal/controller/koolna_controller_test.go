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
	"net/url"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
	"github.com/buvis/koolna-operator/internal/markers"
	"github.com/buvis/koolna-operator/internal/podspec"
)

// cleanupKoolna removes a Koolna and its child resources (envtest doesn't run GC).
func cleanupKoolna(name, namespace string) {
	GinkgoHelper()
	meta := metav1.ObjectMeta{Name: name, Namespace: namespace}

	err := k8sClient.Delete(ctx, &koolnav1alpha1.Koolna{ObjectMeta: meta})
	Expect(client.IgnoreNotFound(err)).To(Succeed())
	// Reconcile to process finalizer
	reconciler := &KoolnaReconciler{
		Client:              k8sClient,
		Scheme:              k8sClient.Scheme(),
		GitCloneImage:       testGitCloneImage,
		SessionManagerImage: testSessionManagerImage,
	}
	_, err = reconciler.Reconcile(ctx, reconcile.Request{
		NamespacedName: types.NamespacedName{Name: name, Namespace: namespace},
	})
	Expect(client.IgnoreNotFound(err)).To(Succeed())

	for _, pvcSuffix := range ownedPVCSuffixes {
		deletePVC(name+pvcSuffix, namespace)
	}
	for _, child := range []client.Object{&corev1.Pod{ObjectMeta: meta}, &corev1.Service{ObjectMeta: meta}} {
		Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, child))).To(Succeed(), "%T", child)
	}
}

// expectInvalidField asserts that the API server rejected the object and named the field.
func expectInvalidField(err error, field string) {
	GinkgoHelper()
	Expect(errors.IsInvalid(err)).To(BeTrue(), "want an Invalid error for %s, got: %v", field, err)
	Expect(err.Error()).To(ContainSubstring(field + ": "))
}

// unstructuredKoolna is a valid Koolna with only the required spec fields.
func unstructuredKoolna(name string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": koolnav1alpha1.GroupVersion.String(),
		"kind":       "Koolna",
		"metadata":   map[string]any{"name": name, "namespace": "default"},
		"spec": map[string]any{
			"repo":    "https://github.com/owner/repo",
			"branch":  "main",
			"image":   "ghcr.io/buvis/koolna-base:latest",
			"storage": "1Gi",
		},
	}}
}

var _ = Describe("Koolna Controller", func() {
	const (
		timeout  = 10 * time.Second
		interval = 250 * time.Millisecond
	)

	var reconciler *KoolnaReconciler

	BeforeEach(func() {
		reconciler = &KoolnaReconciler{
			Client:              k8sClient,
			Scheme:              k8sClient.Scheme(),
			GitCloneImage:       testGitCloneImage,
			SessionManagerImage: testSessionManagerImage,
		}
	})

	Context("When creating Koolna", func() {
		const resourceName = "test-create"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should create PVC, Pod, and Service", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					GitSecretRef: "git-creds",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
				},
			}

			By("Creating the Koolna resource")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Checking PVC was created")
			pvc := &corev1.PersistentVolumeClaim{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-workspace",
				Namespace: "default",
			}, pvc)).To(Succeed())
			Expect(pvc.Spec.Resources.Requests[corev1.ResourceStorage]).To(Equal(resource.MustParse("1Gi")))

			By("Checking Pod was created with correct spec")
			pod := &corev1.Pod{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName,
				Namespace: "default",
			}, pod)).To(Succeed())
			Expect(pod.Spec.Containers).To(HaveLen(2))
			Expect(*pod.Spec.ShareProcessNamespace).To(BeTrue())

			koolnaContainer := pod.Spec.Containers[0]
			Expect(koolnaContainer.Name).To(Equal("koolna"))
			Expect(koolnaContainer.Image).To(Equal("ghcr.io/buvis/koolna-base:latest"))
			Expect(koolnaContainer.Command).To(Equal([]string{"sh", "-c", "exec " + markers.BootstrapScript}))
			Expect(koolnaContainer.Ports).To(BeEmpty())
			Expect(koolnaContainer.WorkingDir).To(Equal("/workspace"))
			Expect(koolnaContainer.VolumeMounts).To(HaveLen(2))
			Expect(koolnaContainer.VolumeMounts[0].Name).To(Equal("workspace"))
			Expect(koolnaContainer.VolumeMounts[0].MountPath).To(Equal("/workspace"))
			Expect(koolnaContainer.VolumeMounts[0].SubPath).To(Equal("workspace"))
			Expect(koolnaContainer.VolumeMounts[1].Name).To(Equal("cache"))
			Expect(koolnaContainer.VolumeMounts[1].MountPath).To(Equal("/cache"))
			Expect(koolnaContainer.SecurityContext).NotTo(BeNil())
			Expect(*koolnaContainer.SecurityContext.RunAsUser).To(Equal(int64(1000)))
			Expect(*koolnaContainer.SecurityContext.RunAsGroup).To(Equal(int64(1000)))

			sidecar := pod.Spec.Containers[1]
			Expect(sidecar.Name).To(Equal(sessionManagerContainerName))
			Expect(sidecar.Image).To(Equal(testSessionManagerImage))
			Expect(sidecar.SecurityContext.Capabilities.Add).To(ContainElement(corev1.Capability("SYS_PTRACE")))
			Expect(sidecar.VolumeMounts).To(HaveLen(2))
			Expect(sidecar.VolumeMounts[0].Name).To(Equal("workspace"))
			Expect(sidecar.VolumeMounts[0].MountPath).To(Equal("/workspace"))
			Expect(sidecar.VolumeMounts[1].Name).To(Equal("cache"))
			Expect(sidecar.VolumeMounts[1].MountPath).To(Equal("/cache"))

			By("Checking env vars are on session-manager, not koolna")
			Expect(koolnaContainer.Env).NotTo(BeEmpty())
			sidecarEnvMap := map[string]string{}
			for _, e := range sidecar.Env {
				sidecarEnvMap[e.Name] = e.Value
			}
			Expect(sidecarEnvMap).To(HaveKey("KOOLNA_AUTH_SECRET"))
			Expect(sidecarEnvMap["KOOLNA_AUTH_SECRET"]).To(Equal("test-create-auth"))
			Expect(sidecarEnvMap).To(HaveKey("KOOLNA_SHARED_SECRET"))
			Expect(sidecarEnvMap["KOOLNA_SHARED_SECRET"]).To(Equal("koolna-credentials"))
			Expect(sidecarEnvMap).To(HaveKey("KOOLNA_NAMESPACE"))
			Expect(sidecarEnvMap).NotTo(HaveKey("KOOLNA_HOME"))
			Expect(sidecarEnvMap).NotTo(HaveKey("KOOLNA_UID"))
			Expect(sidecarEnvMap).NotTo(HaveKey("KOOLNA_USERNAME"))
			Expect(sidecarEnvMap).To(HaveKey("KOOLNA_CREDENTIAL_PATHS"))
			Expect(sidecarEnvMap["KOOLNA_CREDENTIAL_PATHS"]).To(Equal(".claude/.credentials.json,.claude.json,.codex"))

			By("Checking workspace and cache volumes")
			Expect(pod.Spec.Volumes).To(HaveLen(2))
			Expect(pod.Spec.Volumes[0].Name).To(Equal("workspace"))
			Expect(pod.Spec.Volumes[0].PersistentVolumeClaim).NotTo(BeNil())
			Expect(pod.Spec.Volumes[1].Name).To(Equal("cache"))
			Expect(pod.Spec.Volumes[1].PersistentVolumeClaim).NotTo(BeNil())

			By("Checking Service was created")
			svc := &corev1.Service{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName,
				Namespace: "default",
			}, svc)).To(Succeed())
			Expect(svc.Spec.Ports[0].Port).To(Equal(int32(3000)))

			By("Simulating kubelet setting pod to Running")
			pod.Status.Phase = corev1.PodRunning
			pod.Status.PodIP = "10.0.0.1"
			Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())

			By("Reconciling again to pick up pod status")
			_, err = reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Checking status was updated")
			updated := &koolnav1alpha1.Koolna{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, updated)).To(Succeed())
			Expect(updated.Status.Phase).To(Equal(koolnav1alpha1.KoolnaPhaseRunning))
			Expect(updated.Status.PodName).To(Equal(resourceName))
			Expect(updated.Status.PVCName).To(Equal(resourceName + "-workspace"))
			Expect(updated.Status.CurrentBranch).To(Equal("main"))
		})
	})

	Context("When using Spec.Images overrides", func() {
		const resourceName = "test-images-override"
		const overrideGitClone = "ghcr.io/buvis/koolna-git-clone:override@sha256:cafe000000000000000000000000000000000000000000000000000000000000"
		const overrideSessionManager = "ghcr.io/buvis/koolna-session-manager:override@sha256:beef000000000000000000000000000000000000000000000000000000000000"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should propagate Spec.Images.SessionManager and GitClone overrides into the rendered pod", func() {
			gc := overrideGitClone
			sm := overrideSessionManager
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
					Images: &koolnav1alpha1.KoolnaImages{
						GitClone:       &gc,
						SessionManager: &sm,
					},
				},
			}

			By("Creating the Koolna resource with image overrides")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying overrides flow through to the rendered Pod")
			pod := &corev1.Pod{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName,
				Namespace: "default",
			}, pod)).To(Succeed())

			Expect(pod.Spec.InitContainers).To(HaveLen(1))
			Expect(pod.Spec.InitContainers[0].Name).To(Equal("git-clone"))
			Expect(pod.Spec.InitContainers[0].Image).To(Equal(overrideGitClone),
				"per-CR Spec.Images.GitClone override should reach the init container")

			var sidecarImage string
			for _, c := range pod.Spec.Containers {
				if c.Name == sessionManagerContainerName {
					sidecarImage = c.Image
				}
			}
			Expect(sidecarImage).To(Equal(overrideSessionManager),
				"per-CR Spec.Images.SessionManager override should reach the sidecar")
		})

		It("should reject Spec.Images.GitClone without a digest at admission", func() {
			invalid := "ghcr.io/buvis/koolna-git-clone:latest"
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
					Images: &koolnav1alpha1.KoolnaImages{
						GitClone: &invalid,
					},
				},
			}
			err := k8sClient.Create(ctx, koolna)
			Expect(err).To(HaveOccurred(),
				"CR with non-digest-pinned Spec.Images.GitClone must be rejected by CRD pattern validation")
			Expect(err.Error()).To(ContainSubstring("spec.images.gitClone"),
				"validation error should mention the offending field")
		})

		It("should reject Spec.Images.SessionManager without a digest at admission", func() {
			invalid := "ghcr.io/buvis/koolna-session-manager:latest"
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
					Images: &koolnav1alpha1.KoolnaImages{
						SessionManager: &invalid,
					},
				},
			}
			err := k8sClient.Create(ctx, koolna)
			Expect(err).To(HaveOccurred(),
				"CR with non-digest-pinned Spec.Images.SessionManager must be rejected by CRD pattern validation")
			Expect(err.Error()).To(ContainSubstring("spec.images.sessionManager"),
				"validation error should mention the offending field")
		})

		It("should fall back to ConfigMap defaults when Spec.Images is unset", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
				},
			}

			By("Creating the Koolna resource without overrides")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying ConfigMap defaults (set on the reconciler) flow through")
			pod := &corev1.Pod{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName,
				Namespace: "default",
			}, pod)).To(Succeed())

			Expect(pod.Spec.InitContainers[0].Image).To(Equal(testGitCloneImage))

			var sidecarImage string
			for _, c := range pod.Spec.Containers {
				if c.Name == sessionManagerContainerName {
					sidecarImage = c.Image
				}
			}
			Expect(sidecarImage).To(Equal(testSessionManagerImage))
		})
	})

	Context("When suspending Koolna", func() {
		const resourceName = "test-suspend"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should delete Pod but keep PVC", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					GitSecretRef: "git-creds",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
				},
			}

			By("Creating the Koolna resource")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying Pod exists")
			pod := &corev1.Pod{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName,
				Namespace: "default",
			}, pod)).To(Succeed())

			By("Suspending the Koolna")
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, koolna)).To(Succeed())
			koolna.Spec.Suspended = true
			Expect(k8sClient.Update(ctx, koolna)).To(Succeed())

			By("Reconciling after suspend")
			_, err = reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Checking Pod was deleted")
			err = k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName,
				Namespace: "default",
			}, pod)
			Expect(errors.IsNotFound(err)).To(BeTrue())

			By("Checking PVC still exists")
			pvc := &corev1.PersistentVolumeClaim{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-workspace",
				Namespace: "default",
			}, pvc)).To(Succeed())

			By("Checking status reflects suspended state")
			updated := &koolnav1alpha1.Koolna{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, updated)).To(Succeed())
			Expect(updated.Status.Phase).To(Equal(koolnav1alpha1.KoolnaPhaseSuspended))
			Expect(updated.Status.PodName).To(BeEmpty())
		})
	})

	Context("When deleting Koolna with deletionPolicy=Delete", func() {
		const resourceName = "test-delete-policy"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should delete PVC when Koolna is deleted", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:           "https://github.com/owner/repo",
					Branch:         "main",
					GitSecretRef:   "git-creds",
					Image:          "ghcr.io/buvis/koolna-base:latest",
					Storage:        resource.MustParse("1Gi"),
					DeletionPolicy: koolnav1alpha1.DeletionPolicyDelete,
				},
			}

			By("Creating the Koolna resource")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources and add finalizer")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying PVC exists")
			pvc := &corev1.PersistentVolumeClaim{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-workspace",
				Namespace: "default",
			}, pvc)).To(Succeed())

			By("Verifying finalizer was added")
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, koolna)).To(Succeed())
			Expect(koolna.Finalizers).To(ContainElement(finalizerName))

			By("Deleting the Koolna resource")
			Expect(k8sClient.Delete(ctx, koolna)).To(Succeed())

			By("Reconciling deletion - finalizer should delete PVC")
			_, err = reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Checking PVC was deleted or marked for deletion by handleDeletion")
			// In envtest, GC doesn't run, so we check if deletion was initiated
			Eventually(func() bool {
				freshPvc := &corev1.PersistentVolumeClaim{}
				err := k8sClient.Get(ctx, types.NamespacedName{
					Name:      resourceName + "-workspace",
					Namespace: "default",
				}, freshPvc)
				if errors.IsNotFound(err) {
					return true
				}
				// Check if marked for deletion (has DeletionTimestamp)
				return err == nil && freshPvc.DeletionTimestamp != nil
			}, timeout, interval).Should(BeTrue())

			By("Checking cache PVC was also deleted")
			Eventually(func() bool {
				freshPvc := &corev1.PersistentVolumeClaim{}
				err := k8sClient.Get(ctx, types.NamespacedName{
					Name:      resourceName + "-cache",
					Namespace: "default",
				}, freshPvc)
				if errors.IsNotFound(err) {
					return true
				}
				return err == nil && freshPvc.DeletionTimestamp != nil
			}, timeout, interval).Should(BeTrue())
		})
	})

	Context("When deleting Koolna with deletionPolicy=Retain", func() {
		const resourceName = "test-retain-policy"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should retain PVC when Koolna is deleted", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:           "https://github.com/owner/repo",
					Branch:         "main",
					GitSecretRef:   "git-creds",
					Image:          "ghcr.io/buvis/koolna-base:latest",
					Storage:        resource.MustParse("1Gi"),
					DeletionPolicy: koolnav1alpha1.DeletionPolicyRetain,
				},
			}

			By("Creating the Koolna resource")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources and add finalizer")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying PVC exists")
			pvc := &corev1.PersistentVolumeClaim{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-workspace",
				Namespace: "default",
			}, pvc)).To(Succeed())

			By("Deleting the Koolna resource")
			Expect(k8sClient.Delete(ctx, koolna)).To(Succeed())

			By("Reconciling deletion")
			_, err = reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Checking workspace PVC still exists (finalizer did not delete it)")
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-workspace",
				Namespace: "default",
			}, pvc)).To(Succeed())

			By("Checking cache PVC still exists (finalizer did not delete it)")
			cachePvc := &corev1.PersistentVolumeClaim{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-cache",
				Namespace: "default",
			}, cachePvc)).To(Succeed())

			By("Checking neither PVC is marked for deletion")
			Expect(pvc.DeletionTimestamp).To(BeNil())
			Expect(cachePvc.DeletionTimestamp).To(BeNil())
		})
	})

	Context("Cache PVC lifecycle", func() {
		It("should create cache PVC with default 5Gi size", func() {
			const resourceName = "test-cache-default"
			defer func() { cleanupKoolna(resourceName, "default") }()

			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					GitSecretRef: "git-creds",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
				},
			}

			By("Creating the Koolna resource")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Checking cache PVC was created with default 5Gi size")
			pvc := &corev1.PersistentVolumeClaim{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-cache",
				Namespace: "default",
			}, pvc)).To(Succeed())
			Expect(pvc.Spec.Resources.Requests[corev1.ResourceStorage]).To(Equal(resource.MustParse("5Gi")))
		})

		It("should create cache PVC with custom size", func() {
			const resourceName = "test-cache-custom"
			defer func() { cleanupKoolna(resourceName, "default") }()

			q := resource.MustParse("10Gi")
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					GitSecretRef: "git-creds",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
					CacheSize:    &q,
				},
			}

			By("Creating the Koolna resource")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Checking cache PVC was created with custom 10Gi size")
			pvc := &corev1.PersistentVolumeClaim{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-cache",
				Namespace: "default",
			}, pvc)).To(Succeed())
			Expect(pvc.Spec.Resources.Requests[corev1.ResourceStorage]).To(Equal(resource.MustParse("10Gi")))
		})

		It("should create cache PVC with custom storage class", func() {
			const resourceName = "test-cache-sc"
			defer func() { cleanupKoolna(resourceName, "default") }()

			sc := "fast-ssd"
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:              "https://github.com/owner/repo",
					Branch:            "main",
					GitSecretRef:      "git-creds",
					Image:             "ghcr.io/buvis/koolna-base:latest",
					Storage:           resource.MustParse("1Gi"),
					CacheStorageClass: &sc,
				},
			}

			By("Creating the Koolna resource")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Checking cache PVC has custom storage class")
			pvc := &corev1.PersistentVolumeClaim{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-cache",
				Namespace: "default",
			}, pvc)).To(Succeed())
			Expect(pvc.Spec.StorageClassName).To(Equal(&sc))
		})

		It("should set cachePVCName in status after reconcile", func() {
			const resourceName = "test-cache-status"
			defer func() { cleanupKoolna(resourceName, "default") }()

			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					GitSecretRef: "git-creds",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
				},
			}

			By("Creating the Koolna resource")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Checking status has cachePVCName set")
			updated := &koolnav1alpha1.Koolna{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, updated)).To(Succeed())
			Expect(updated.Status.CachePVCName).To(Equal(resourceName + "-cache"))
		})
	})

	Context("When Koolna has invalid repo format", func() {
		const resourceName = "test-invalid-repo"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should be rejected at admission", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "invalid repo$(evil)",
					Branch:       "main",
					GitSecretRef: "git-creds",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
				},
			}

			expectInvalidField(k8sClient.Create(ctx, koolna), "spec.repo")
		})
	})

	Context("When Koolna has invalid branch format", func() {
		const resourceName = "test-invalid-branch"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should be rejected at admission", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main; rm -rf /",
					GitSecretRef: "git-creds",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
				},
			}

			expectInvalidField(k8sClient.Create(ctx, koolna), "spec.branch")
		})
	})

	Context("When Koolna has invalid dotfilesRepo format", func() {
		const resourceName = "test-invalid-dotfiles"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should be rejected at admission", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					GitSecretRef: "git-creds",
					DotfilesRepo: "not a valid repo",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
				},
			}

			expectInvalidField(k8sClient.Create(ctx, koolna), "spec.dotfilesRepo")
		})
	})

	Context("When Koolna has an unknown dotfilesMethod", func() {
		const resourceName = "test-invalid-method"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should be rejected at admission", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:           "https://github.com/owner/repo",
					Branch:         "main",
					GitSecretRef:   "git-creds",
					DotfilesMethod: "bogus",
					Image:          "ghcr.io/buvis/koolna-base:latest",
					Storage:        resource.MustParse("1Gi"),
				},
			}

			expectInvalidField(k8sClient.Create(ctx, koolna), "spec.dotfilesMethod")
		})
	})

	Context("When admission validates spec values", func() {
		const resourceName = "test-admission"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		DescribeTable("should reject a value that only resembles a valid one",
			func(field string, mutate func(*koolnav1alpha1.KoolnaSpec)) {
				koolna := newOwnershipKoolna(resourceName)
				mutate(&koolna.Spec)
				expectInvalidField(k8sClient.Create(ctx, koolna), field)
			},
			Entry("repo is empty", "spec.repo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "" }),
			Entry("repo is an http URL", "spec.repo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "http://github.com/owner/repo" }),
			Entry("repo URL has no path", "spec.repo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "https://github.com/" }),
			Entry("legacy repo has a third segment", "spec.repo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "owner/repo/extra" }),
			Entry("legacy repo has a trailing command", "spec.repo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "owner/repo;id" }),
			Entry("repo URL has a prefix", "spec.repo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "x https://github.com/owner/repo" }),
			Entry("legacy repo has a trailing substitution", "spec.repo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "owner/repo$(id)" }),
			Entry("legacy repo owner has a space", "spec.repo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "owner name/repo" }),
			Entry("repo URL has a second line", "spec.repo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "https://github.com/owner/repo\nid" }),
			Entry("repo URL has no host", "spec.repo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "https:///owner/repo" }),
			Entry("branch is empty", "spec.branch",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = "" }),
			Entry("branch has a leading space", "spec.branch",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = " main" }),
			Entry("branch has a trailing substitution", "spec.branch",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = "main$(id)" }),
			Entry("branch has backticks", "spec.branch",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = "main`id`" }),
			Entry("branch has a pipe", "spec.branch",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = "main|id" }),
			Entry("branch has an inner space", "spec.branch",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = "main dev" }),
			Entry("branch has a second line", "spec.branch",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = "main\nid" }),
			Entry("dotfilesRepo has one segment", "spec.dotfilesRepo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesRepo = "dotfiles" }),
			Entry("dotfilesRepo has a third segment", "spec.dotfilesRepo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesRepo = "owner/dotfiles/extra" }),
			Entry("dotfilesRepo is an http URL", "spec.dotfilesRepo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesRepo = "http://github.com/owner/dotfiles" }),
			Entry("dotfilesRepo URL has a prefix", "spec.dotfilesRepo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesRepo = "x https://github.com/owner/dotfiles" }),
			Entry("dotfilesRepo URL has no path", "spec.dotfilesRepo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesRepo = "https://github.com/" }),
			Entry("dotfilesRepo has a trailing substitution", "spec.dotfilesRepo",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesRepo = "owner/dotfiles$(id)" }),
			Entry("dotfilesMethod has another case", "spec.dotfilesMethod",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesMethod = "Clone" }),
			Entry("dotfilesMethod is a prefix of a method", "spec.dotfilesMethod",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesMethod = "bare" }),
			Entry("dotfilesMethod has a trailing command", "spec.dotfilesMethod",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesMethod = "clone;id" }),
			Entry("dotfilesMethod starts with a method", "spec.dotfilesMethod",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesMethod = "clonefoo" }),
		)

		DescribeTable("should store a valid value unchanged",
			func(mutate func(*koolnav1alpha1.KoolnaSpec)) {
				koolna := newOwnershipKoolna(resourceName)
				mutate(&koolna.Spec)
				want := koolna.Spec.DeepCopy()
				Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

				stored := &koolnav1alpha1.Koolna{}
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(koolna), stored)).To(Succeed())
				Expect(stored.Spec.Repo).To(Equal(want.Repo))
				Expect(stored.Spec.Branch).To(Equal(want.Branch))
				Expect(stored.Spec.DotfilesRepo).To(Equal(want.DotfilesRepo))
				Expect(stored.Spec.DotfilesMethod).To(Equal(want.DotfilesMethod))
			},
			Entry("legacy repo", func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "owner/repo" }),
			Entry("legacy repo with punctuation", func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "my-org/my_repo.io" }),
			Entry("repo URL with nested groups",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "https://gitlab.com/group/sub/project.git" }),
			Entry("repo URL with a port, capitals and digits",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "https://git.example.com:8443/Team1/repo2" }),
			Entry("legacy repo with capitals and digits",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Repo = "Owner1/Repo2" }),
			Entry("branch with slashes and punctuation",
				func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = "feature/my_fix-1.2" }),
			Entry("branch master", func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = "master" }),
			Entry("branch with capitals and digits", func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = "JIRA-123" }),
			Entry("branch with two slashes", func(s *koolnav1alpha1.KoolnaSpec) { s.Branch = "release/v1/rc" }),
			Entry("legacy dotfilesRepo", func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesRepo = "owner/dotfiles" }),
			Entry("legacy dotfilesRepo with punctuation",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesRepo = "my-org/dot_files.git" }),
			Entry("dotfilesRepo URL with nested groups",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesRepo = "https://gitlab.com/group/sub/dotfiles" }),
			Entry("dotfilesRepo URL",
				func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesRepo = "https://github.com/owner/dotfiles" }),
			Entry("method none", func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesMethod = "none" }),
			Entry("method bare-git", func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesMethod = "bare-git" }),
			Entry("method clone", func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesMethod = "clone" }),
			Entry("method command", func(s *koolnav1alpha1.KoolnaSpec) { s.DotfilesMethod = "command" }),
		)

		// The Go type drops empty strings (omitempty), so an explicit "" needs an
		// unstructured object.
		DescribeTable("should reject an explicit empty optional field",
			func(field string) {
				koolna := unstructuredKoolna(resourceName)
				Expect(unstructured.SetNestedField(koolna.Object, "", "spec", field)).To(Succeed())
				expectInvalidField(k8sClient.Create(ctx, koolna), "spec."+field)
			},
			Entry("dotfilesRepo", "dotfilesRepo"),
			Entry("dotfilesMethod", "dotfilesMethod"),
		)

		DescribeTable("should reject an omitted required field",
			func(field string) {
				koolna := unstructuredKoolna(resourceName)
				unstructured.RemoveNestedField(koolna.Object, "spec", field)
				expectInvalidField(k8sClient.Create(ctx, koolna), "spec."+field)
			},
			Entry("repo", "repo"),
			Entry("branch", "branch"),
		)

		It("should accept omitted optional fields and leave them unset", func() {
			koolna := unstructuredKoolna(resourceName)
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			spec, found, err := unstructured.NestedMap(koolna.Object, "spec")
			Expect(err).NotTo(HaveOccurred())
			Expect(found).To(BeTrue())
			Expect(spec).To(HaveKeyWithValue("repo", "https://github.com/owner/repo"))
			Expect(spec).NotTo(HaveKey("dotfilesRepo"))
			Expect(spec).NotTo(HaveKey("dotfilesMethod"))
		})
	})

	Context("When building git-clone init container", func() {
		It("should use the koolna-git-clone image with no inline script", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{Name: "test-initc", Namespace: "default"},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					GitSecretRef: "git-creds",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
				},
			}
			c := podspec.BuildGitCloneInitContainer(koolna, testGitCloneImage)
			Expect(c.Image).To(HavePrefix("ghcr.io/buvis/koolna-git-clone"))
			Expect(c.Command).To(BeEmpty())
			Expect(c.Args).To(BeEmpty())
		})

		It("should pass REPO_URL, REPO_BRANCH, and git credential env vars", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{Name: "test-initc-env", Namespace: "default"},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					GitSecretRef: "git-creds",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
				},
			}
			c := podspec.BuildGitCloneInitContainer(koolna, testGitCloneImage)
			names := make([]string, len(c.Env))
			for i, e := range c.Env {
				names[i] = e.Name
			}
			Expect(names).To(ContainElements(
				"REPO_URL", "REPO_BRANCH",
				"GIT_USERNAME", "GIT_TOKEN", "GIT_NAME", "GIT_EMAIL",
			))
		})

		It("should omit git credential env vars when gitSecretRef is empty", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{Name: "test-initc-nocred", Namespace: "default"},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
				},
			}
			c := podspec.BuildGitCloneInitContainer(koolna, testGitCloneImage)
			for _, e := range c.Env {
				Expect(e.Name).NotTo(Equal("GIT_USERNAME"))
				Expect(e.Name).NotTo(Equal("GIT_TOKEN"))
			}
		})

		It("should mount the workspace and cache volumes", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{Name: "test-initc-vol", Namespace: "default"},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
				},
			}
			c := podspec.BuildGitCloneInitContainer(koolna, testGitCloneImage)
			mounts := make(map[string]string, len(c.VolumeMounts))
			for _, m := range c.VolumeMounts {
				mounts[m.Name] = m.MountPath
			}
			Expect(mounts[podspec.WorkspaceVolumeName]).To(Equal("/workspace"))
			Expect(mounts[podspec.CacheVolumeName]).To(Equal("/cache"))
		})
	})

	Context("When building dotfiles env vars", func() {
		It("should not include git secret env vars (now in buildGitCredentialEnvVars)", func() {
			cfg := podspec.DotfilesConfig{Repo: "https://github.com/owner/dotfiles"}
			envVars := podspec.BuildDotfilesEnvVars(cfg)
			Expect(envVars).NotTo(BeEmpty())
			names := make([]string, len(envVars))
			for i, e := range envVars {
				names[i] = e.Name
			}
			Expect(names).To(ContainElement("DOTFILES_REPO"))
			Expect(names).To(ContainElement("DOTFILES_METHOD"))
			Expect(names).NotTo(ContainElement("GIT_USERNAME"))
			Expect(names).NotTo(ContainElement("GIT_TOKEN"))
		})

		It("should return nil when repo is empty", func() {
			cfg := podspec.DotfilesConfig{}
			envVars := podspec.BuildDotfilesEnvVars(cfg)
			Expect(envVars).To(BeNil())
		})

		It("should default method to clone", func() {
			cfg := podspec.DotfilesConfig{Repo: "https://github.com/owner/dotfiles"}
			envVars := podspec.BuildDotfilesEnvVars(cfg)
			var method string
			for _, e := range envVars {
				if e.Name == "DOTFILES_METHOD" {
					method = e.Value
				}
			}
			Expect(method).To(Equal("clone"))
		})

		It("should include DOTFILES_BARE_DIR when set", func() {
			cfg := podspec.DotfilesConfig{Repo: "https://github.com/owner/dotfiles", Method: "bare-git", BareDir: ".buvis"}
			envVars := podspec.BuildDotfilesEnvVars(cfg)
			names := make([]string, len(envVars))
			for i, e := range envVars {
				names[i] = e.Name
			}
			Expect(names).To(ContainElement("DOTFILES_BARE_DIR"))
		})

		It("should return nil when method is none", func() {
			cfg := podspec.DotfilesConfig{Method: "none", Repo: "https://github.com/owner/dotfiles"}
			envVars := podspec.BuildDotfilesEnvVars(cfg)
			Expect(envVars).To(BeNil())
		})

		It("should support command method without repo", func() {
			cfg := podspec.DotfilesConfig{Method: "command", Command: "curl -Ls https://example.com | bash"}
			envVars := podspec.BuildDotfilesEnvVars(cfg)
			Expect(envVars).NotTo(BeEmpty())
			names := make([]string, len(envVars))
			for i, e := range envVars {
				names[i] = e.Name
			}
			Expect(names).To(ContainElement("DOTFILES_METHOD"))
			Expect(names).To(ContainElement("DOTFILES_COMMAND"))
			Expect(names).NotTo(ContainElement("DOTFILES_REPO"))
		})

		It("should support command method", func() {
			cfg := podspec.DotfilesConfig{Method: "command", Command: "curl -Ls https://example.com | bash"}
			envVars := podspec.BuildDotfilesEnvVars(cfg)
			names := make([]string, len(envVars))
			for i, e := range envVars {
				names[i] = e.Name
			}
			Expect(names).To(ContainElement("DOTFILES_METHOD"))
			Expect(names).To(ContainElement("DOTFILES_COMMAND"))
			Expect(names).NotTo(ContainElement("DOTFILES_REPO"))
		})

		It("should not set DOTFILES_BARE_DIR for clone method", func() {
			cfg := podspec.DotfilesConfig{Repo: "https://github.com/owner/dotfiles", Method: "clone", BareDir: ".stale"}
			envVars := podspec.BuildDotfilesEnvVars(cfg)
			names := make([]string, len(envVars))
			for i, e := range envVars {
				names[i] = e.Name
			}
			Expect(names).NotTo(ContainElement("DOTFILES_BARE_DIR"))
		})
	})

	Context("When resolving repo URLs", func() {
		It("should pass through full HTTPS URLs", func() {
			Expect(podspec.ResolveRepoURL("https://github.com/owner/repo")).To(Equal("https://github.com/owner/repo"))
			Expect(podspec.ResolveRepoURL("https://gitlab.com/group/project")).To(Equal("https://gitlab.com/group/project"))
		})

		It("should prepend https://github.com/ for legacy format", func() {
			Expect(podspec.ResolveRepoURL("owner/repo")).To(Equal("https://github.com/owner/repo"))
		})
	})

	Context("When validating spec with URLs", func() {
		It("should accept full HTTPS URLs", func() {
			spec := koolnav1alpha1.KoolnaSpec{
				Repo:    "https://gitlab.com/group/project",
				Branch:  "main",
				Image:   "ghcr.io/buvis/koolna-base:latest",
				Storage: resource.MustParse("1Gi"),
			}
			Expect(validateSpec(spec)).To(Succeed())
		})

		It("should accept legacy owner/repo format", func() {
			spec := koolnav1alpha1.KoolnaSpec{
				Repo:    "owner/repo",
				Branch:  "main",
				Image:   "ghcr.io/buvis/koolna-base:latest",
				Storage: resource.MustParse("1Gi"),
			}
			Expect(validateSpec(spec)).To(Succeed())
		})

		It("should reject invalid repo format", func() {
			spec := koolnav1alpha1.KoolnaSpec{
				Repo:    "not-a-valid-repo",
				Branch:  "main",
				Image:   "ghcr.io/buvis/koolna-base:latest",
				Storage: resource.MustParse("1Gi"),
			}
			Expect(validateSpec(spec)).NotTo(Succeed())
		})
	})

	Context("When resuming suspended Koolna", func() {
		const resourceName = "test-resume"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should create Pod when resumed", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					GitSecretRef: "git-creds",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
					Suspended:    true,
				},
			}

			By("Creating suspended Koolna")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling suspended state")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying no Pod exists")
			pod := &corev1.Pod{}
			err = k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, pod)
			Expect(errors.IsNotFound(err)).To(BeTrue())

			By("Verifying PVC exists")
			pvc := &corev1.PersistentVolumeClaim{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-workspace",
				Namespace: "default",
			}, pvc)).To(Succeed())

			By("Resuming the Koolna")
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, koolna)).To(Succeed())
			koolna.Spec.Suspended = false
			Expect(k8sClient.Update(ctx, koolna)).To(Succeed())

			By("Reconciling after resume")
			_, err = reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying Pod was created")
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, pod)).To(Succeed())

			By("Simulating kubelet setting pod to Running")
			pod.Status.Phase = corev1.PodRunning
			pod.Status.PodIP = "10.0.0.2"
			Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())

			By("Reconciling again to pick up pod status")
			_, err = reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying status is Running")
			updated := &koolnav1alpha1.Koolna{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, updated)).To(Succeed())
			Expect(updated.Status.Phase).To(Equal(koolnav1alpha1.KoolnaPhaseRunning))
		})
	})

	Context("When creating Koolna with fixed workspace paths", func() {
		const resourceName = "test-fixed-paths"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should use fixed /workspace and /cache paths", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "python:3.12",
					Storage: resource.MustParse("1Gi"),
				},
			}

			By("Creating the Koolna resource")
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			By("Reconciling to create resources")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			By("Checking Pod uses fixed paths")
			pod := &corev1.Pod{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName,
				Namespace: "default",
			}, pod)).To(Succeed())

			koolnaContainer := pod.Spec.Containers[0]
			Expect(koolnaContainer.WorkingDir).To(Equal("/workspace"))
			Expect(koolnaContainer.VolumeMounts[0].MountPath).To(Equal("/workspace"))
			Expect(koolnaContainer.SecurityContext).NotTo(BeNil())
			Expect(*koolnaContainer.SecurityContext.RunAsUser).To(Equal(int64(1000)))
			Expect(koolnaContainer.Command).To(Equal([]string{"sh", "-c", "exec " + markers.BootstrapScript}))
		})
	})

	Context("When validating spec fields", func() {
		It("should accept a valid minimal spec", func() {
			spec := koolnav1alpha1.KoolnaSpec{
				Repo:    "https://github.com/owner/repo",
				Branch:  "main",
				Image:   "ghcr.io/buvis/koolna-base:latest",
				Storage: resource.MustParse("1Gi"),
			}
			Expect(validateSpec(spec)).To(Succeed())
		})

		It("should reject invalid branch format", func() {
			for _, branch := range []string{"main; rm -rf /", "feature/$(id)"} {
				spec := koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  branch,
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
				}
				Expect(validateSpec(spec)).To(MatchError(ContainSubstring("invalid branch")), branch)
			}
		})

		It("should reject invalid dotfilesRepo format", func() {
			for _, repo := range []string{"not a valid repo", "owner/dotfiles/extra"} {
				spec := koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					DotfilesRepo: repo,
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
				}
				Expect(validateSpec(spec)).To(MatchError(ContainSubstring("invalid dotfilesRepo")), repo)
			}
		})

		It("should not echo the login of a rejected repo or dotfilesRepo", func() {
			logins := []struct{ user, password, suffix string }{
				{user: "alice", password: "s3cretAlpha"},
				{user: "bob", password: "p@ss w0rd/Beta"},
				// a value that does not parse as a URL still holds the login
				{user: "carol", password: "s3cretGamma", suffix: " $(id)"},
			}
			for _, login := range logins {
				userinfo := url.UserPassword(login.user, login.password)
				rejected := (&url.URL{Scheme: "http", User: userinfo, Host: "git.example.com", Path: "/owner/repo"}).String() + login.suffix
				valid := koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
				}
				badRepo, badDotfiles := valid, valid
				badRepo.Repo = rejected
				badDotfiles.DotfilesRepo = rejected

				for prefix, spec := range map[string]koolnav1alpha1.KoolnaSpec{
					"invalid repo format":         badRepo,
					"invalid dotfilesRepo format": badDotfiles,
				} {
					err := validateSpec(spec)
					Expect(err).To(MatchError(HavePrefix(prefix)), login.user)
					Expect(err.Error()).NotTo(ContainSubstring(login.password), prefix)
					Expect(err.Error()).NotTo(ContainSubstring(userinfo.String()), prefix)
					Expect(err.Error()).NotTo(ContainSubstring(login.user), prefix)
				}
			}
		})
	})

	Context("When reconciling credentials", func() {
		const sharedSecretName = "koolna-credentials"

		// Helper to create a per-pod credential secret
		createCredentialSecret := func(name string, data map[string][]byte) {
			secret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      name,
					Namespace: "default",
					Labels: map[string]string{
						"koolna.buvis.net/type": "credentials",
					},
				},
				Data: data,
			}
			Expect(k8sClient.Create(ctx, secret)).To(Succeed())
		}

		// Helper to clean up secrets created during tests
		cleanupSecrets := func(names ...string) {
			for _, name := range names {
				secret := &corev1.Secret{}
				if err := k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: "default"}, secret); err == nil {
					_ = k8sClient.Delete(ctx, secret)
				}
			}
		}

		AfterEach(func() {
			cleanupSecrets(sharedSecretName)
		})

		It("should not create koolna-credentials when no credential secrets exist", func() {
			err := reconciler.reconcileCredentials(ctx, "default")
			Expect(err).NotTo(HaveOccurred())

			secret := &corev1.Secret{}
			err = k8sClient.Get(ctx, types.NamespacedName{Name: sharedSecretName, Namespace: "default"}, secret)
			Expect(errors.IsNotFound(err)).To(BeTrue())
		})

		It("should create koolna-credentials from single per-pod secret", func() {
			createCredentialSecret("pod-a-creds", map[string][]byte{
				"claude": []byte("token1"),
			})
			defer cleanupSecrets("pod-a-creds")

			err := reconciler.reconcileCredentials(ctx, "default")
			Expect(err).NotTo(HaveOccurred())

			secret := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: sharedSecretName, Namespace: "default"}, secret)).To(Succeed())
			Expect(secret.Data).To(HaveKeyWithValue("claude", []byte("token1")))
		})

		It("should merge data from multiple per-pod secrets", func() {
			createCredentialSecret("pod-b-creds", map[string][]byte{
				"claude": []byte("token1"),
			})
			createCredentialSecret("pod-c-creds", map[string][]byte{
				"codex": []byte("token2"),
			})
			defer cleanupSecrets("pod-b-creds", "pod-c-creds")

			err := reconciler.reconcileCredentials(ctx, "default")
			Expect(err).NotTo(HaveOccurred())

			secret := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: sharedSecretName, Namespace: "default"}, secret)).To(Succeed())
			Expect(secret.Data).To(HaveKeyWithValue("claude", []byte("token1")))
			Expect(secret.Data).To(HaveKeyWithValue("codex", []byte("token2")))
		})

		It("should use last-write-wins for duplicate keys by resource version", func() {
			// Create first secret (lower ResourceVersion)
			createCredentialSecret("dup-first", map[string][]byte{
				"claude": []byte("old-value"),
			})

			// Create second secret (higher ResourceVersion, since envtest increments)
			createCredentialSecret("dup-second", map[string][]byte{
				"claude": []byte("new-value"),
			})
			defer cleanupSecrets("dup-first", "dup-second")

			err := reconciler.reconcileCredentials(ctx, "default")
			Expect(err).NotTo(HaveOccurred())

			secret := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: sharedSecretName, Namespace: "default"}, secret)).To(Succeed())
			// Second secret has higher ResourceVersion, so its value wins
			Expect(secret.Data).To(HaveKeyWithValue("claude", []byte("new-value")))
		})

		It("should pick most recently updated secret for duplicate keys", func() {
			// Create two secrets
			createCredentialSecret("upd-a", map[string][]byte{
				"claude": []byte("initial-a"),
			})
			createCredentialSecret("upd-b", map[string][]byte{
				"claude": []byte("initial-b"),
			})

			// Update the first secret (now has higher ResourceVersion than upd-b)
			updA := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "upd-a", Namespace: "default"}, updA)).To(Succeed())
			updA.Data["claude"] = []byte("updated-a")
			Expect(k8sClient.Update(ctx, updA)).To(Succeed())
			defer cleanupSecrets("upd-a", "upd-b")

			err := reconciler.reconcileCredentials(ctx, "default")
			Expect(err).NotTo(HaveOccurred())

			secret := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: sharedSecretName, Namespace: "default"}, secret)).To(Succeed())
			// upd-a was updated after upd-b was created, so upd-a has higher ResourceVersion
			Expect(secret.Data).To(HaveKeyWithValue("claude", []byte("updated-a")))
		})

		It("should update existing koolna-credentials", func() {
			// Pre-create koolna-credentials with old data
			oldSecret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      sharedSecretName,
					Namespace: "default",
					Labels: map[string]string{
						"koolna.buvis.net/type": "shared-credentials",
					},
				},
				Data: map[string][]byte{
					"stale": []byte("old-data"),
				},
			}
			Expect(k8sClient.Create(ctx, oldSecret)).To(Succeed())

			createCredentialSecret("pod-d-creds", map[string][]byte{
				"claude": []byte("fresh-token"),
			})
			defer cleanupSecrets("pod-d-creds")

			err := reconciler.reconcileCredentials(ctx, "default")
			Expect(err).NotTo(HaveOccurred())

			secret := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: sharedSecretName, Namespace: "default"}, secret)).To(Succeed())
			Expect(secret.Data).To(HaveKeyWithValue("claude", []byte("fresh-token")))
			Expect(secret.Data).NotTo(HaveKey("stale"))
		})

		It("should delete koolna-credentials when all per-pod secrets are removed", func() {
			createCredentialSecret("pod-f-creds", map[string][]byte{
				"claude": []byte("token1"),
			})

			By("Reconciling to create shared secret")
			err := reconciler.reconcileCredentials(ctx, "default")
			Expect(err).NotTo(HaveOccurred())

			secret := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: sharedSecretName, Namespace: "default"}, secret)).To(Succeed())

			By("Deleting the per-pod secret")
			cleanupSecrets("pod-f-creds")

			By("Reconciling again")
			err = reconciler.reconcileCredentials(ctx, "default")
			Expect(err).NotTo(HaveOccurred())

			By("Checking shared secret is deleted")
			err = k8sClient.Get(ctx, types.NamespacedName{Name: sharedSecretName, Namespace: "default"}, secret)
			Expect(errors.IsNotFound(err)).To(BeTrue())
		})

		It("should label koolna-credentials as shared-credentials", func() {
			createCredentialSecret("pod-e-creds", map[string][]byte{
				"claude": []byte("token1"),
			})
			defer cleanupSecrets("pod-e-creds")

			err := reconciler.reconcileCredentials(ctx, "default")
			Expect(err).NotTo(HaveOccurred())

			secret := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: sharedSecretName, Namespace: "default"}, secret)).To(Succeed())
			Expect(secret.Labels).To(HaveKeyWithValue("koolna.buvis.net/type", "shared-credentials"))
		})
	})

	Describe("Volume layout", func() {
		var koolna *koolnav1alpha1.Koolna

		BeforeEach(func() {
			koolna = &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{Name: "vol-test", Namespace: "default"},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
				},
			}
		})

		It("should mount PVC at /workspace with subpath in main container", func() {
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-workspace", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			koolnaC := pod.Spec.Containers[0]
			var wsMount *corev1.VolumeMount
			for i := range koolnaC.VolumeMounts {
				if koolnaC.VolumeMounts[i].Name == podspec.WorkspaceVolumeName {
					wsMount = &koolnaC.VolumeMounts[i]
					break
				}
			}
			Expect(wsMount).NotTo(BeNil(), "expected volume mount named 'workspace'")
			Expect(wsMount.MountPath).To(Equal("/workspace"))
			Expect(wsMount.SubPath).To(Equal("workspace"))
		})

		It("should mount PVC at /workspace with subpath in sidecar", func() {
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-workspace", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			sidecar := pod.Spec.Containers[1]
			var wsMount *corev1.VolumeMount
			for i := range sidecar.VolumeMounts {
				if sidecar.VolumeMounts[i].Name == podspec.WorkspaceVolumeName {
					wsMount = &sidecar.VolumeMounts[i]
					break
				}
			}
			Expect(wsMount).NotTo(BeNil(), "expected volume mount named 'workspace' on sidecar")
			Expect(wsMount.MountPath).To(Equal("/workspace"))
			Expect(wsMount.SubPath).To(Equal("workspace"))
		})

		It("should mount PVC at /workspace with subpath in init container", func() {
			c := podspec.BuildGitCloneInitContainer(koolna, testGitCloneImage)

			var wsMount *corev1.VolumeMount
			for i := range c.VolumeMounts {
				if c.VolumeMounts[i].Name == podspec.WorkspaceVolumeName {
					wsMount = &c.VolumeMounts[i]
					break
				}
			}
			Expect(wsMount).NotTo(BeNil(), "expected volume mount named 'workspace' on init container")
			Expect(wsMount.MountPath).To(Equal("/workspace"))
			Expect(wsMount.SubPath).To(Equal("workspace"))
		})

		It("should include cache PVC volume in pod spec", func() {
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-cache", "vol-test-cache-pvc", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			var cacheVol *corev1.Volume
			for i := range pod.Spec.Volumes {
				if pod.Spec.Volumes[i].Name == podspec.CacheVolumeName {
					cacheVol = &pod.Spec.Volumes[i]
					break
				}
			}
			Expect(cacheVol).NotTo(BeNil(), "expected volume named 'cache'")
			Expect(cacheVol.PersistentVolumeClaim).NotTo(BeNil(), "expected cache volume to use PVC")
			Expect(cacheVol.PersistentVolumeClaim.ClaimName).To(Equal("vol-test-cache-pvc"))
		})

		It("should mount cache volume at /cache in main container", func() {
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-cache", "vol-test-cache-pvc", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			koolnaC := pod.Spec.Containers[0]
			var cacheMount *corev1.VolumeMount
			for i := range koolnaC.VolumeMounts {
				if koolnaC.VolumeMounts[i].Name == podspec.CacheVolumeName {
					cacheMount = &koolnaC.VolumeMounts[i]
					break
				}
			}
			Expect(cacheMount).NotTo(BeNil(), "expected volume mount named 'cache'")
			Expect(cacheMount.MountPath).To(Equal("/cache"))
		})

		It("should mount cache volume at /cache in sidecar", func() {
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-cache", "vol-test-cache-pvc", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			sidecar := pod.Spec.Containers[1]
			var cacheMount *corev1.VolumeMount
			for i := range sidecar.VolumeMounts {
				if sidecar.VolumeMounts[i].Name == podspec.CacheVolumeName {
					cacheMount = &sidecar.VolumeMounts[i]
					break
				}
			}
			Expect(cacheMount).NotTo(BeNil(), "expected volume mount named 'cache' on sidecar")
			Expect(cacheMount.MountPath).To(Equal("/cache"))
		})

		It("should mount cache volume in init container for .koolna config", func() {
			c := podspec.BuildGitCloneInitContainer(koolna, testGitCloneImage)

			var cacheMount *corev1.VolumeMount
			for i, vm := range c.VolumeMounts {
				if vm.Name == podspec.CacheVolumeName {
					cacheMount = &c.VolumeMounts[i]
				}
			}
			Expect(cacheMount).NotTo(BeNil(), "expected cache volume mount on init container")
			Expect(cacheMount.MountPath).To(Equal("/cache"))
		})

		It("should pass git credential env vars to sidecar when gitSecretRef set", func() {
			koolna.Spec.GitSecretRef = "git-creds"
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-creds", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			sidecar := pod.Spec.Containers[1]
			envNames := map[string]bool{}
			for _, e := range sidecar.Env {
				envNames[e.Name] = true
			}
			Expect(envNames).To(HaveKey("GIT_USERNAME"))
			Expect(envNames).To(HaveKey("GIT_TOKEN"))
			Expect(envNames).To(HaveKey("GIT_NAME"))
			Expect(envNames).To(HaveKey("GIT_EMAIL"))
		})

		It("should not pass git credential env vars to sidecar when gitSecretRef empty", func() {
			koolna.Spec.GitSecretRef = ""
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-no-creds", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			sidecar := pod.Spec.Containers[1]
			for _, e := range sidecar.Env {
				Expect(e.Name).NotTo(Equal("GIT_USERNAME"), "sidecar should not have GIT_USERNAME without gitSecretRef")
				Expect(e.Name).NotTo(Equal("GIT_TOKEN"), "sidecar should not have GIT_TOKEN without gitSecretRef")
			}
		})

		It("should pass REPO_URL to sidecar", func() {
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-repo-url", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			sidecar := pod.Spec.Containers[1]
			var repoURL string
			for _, e := range sidecar.Env {
				if e.Name == "REPO_URL" {
					repoURL = e.Value
					break
				}
			}
			Expect(repoURL).To(Equal("https://github.com/owner/repo"))
		})

		It("should set GIT_CONFIG_GLOBAL on main container pointing to the koolna gitconfig", func() {
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-gitconfig", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			koolnaC := pod.Spec.Containers[0]
			var gitConfigGlobal string
			for _, e := range koolnaC.Env {
				if e.Name == "GIT_CONFIG_GLOBAL" {
					gitConfigGlobal = e.Value
					break
				}
			}
			Expect(gitConfigGlobal).To(Equal(markers.GitConfig))
		})

		It("should not include proxy env vars on containers", func() {
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-no-proxy", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			for _, c := range pod.Spec.Containers {
				for _, e := range c.Env {
					Expect(e.Name).NotTo(Equal("HTTP_PROXY"), "container %s should not have HTTP_PROXY", c.Name)
					Expect(e.Name).NotTo(Equal("HTTPS_PROXY"), "container %s should not have HTTPS_PROXY", c.Name)
				}
			}
		})

		It("should add EnvFrom with SecretRef on both containers when envSecretRef is set", func() {
			koolna.Spec.EnvSecretRef = testEnvSecretRef
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-envfrom", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			for _, c := range pod.Spec.Containers {
				var found bool
				for _, ef := range c.EnvFrom {
					if ef.SecretRef != nil && ef.SecretRef.Name == testEnvSecretRef {
						found = true
						Expect(ef.SecretRef.Optional).NotTo(BeNil())
						Expect(*ef.SecretRef.Optional).To(BeTrue())
					}
				}
				Expect(found).To(BeTrue(), "container %s should have EnvFrom with SecretRef my-env", c.Name)
			}
		})

		It("should not add env secret EnvFrom when envSecretRef is empty", func() {
			koolna.Spec.EnvSecretRef = ""
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-no-envfrom", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			for _, c := range pod.Spec.Containers {
				for _, ef := range c.EnvFrom {
					if ef.SecretRef != nil {
						Expect(ef.SecretRef.Name).NotTo(Equal(""), "unexpected EnvFrom SecretRef on container %s", c.Name)
					}
				}
			}
		})

		It("should include koolna-env-defaults in envFrom before per-workspace secret", func() {
			koolna.Spec.EnvSecretRef = testEnvSecretRef
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-env-defaults", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			for _, c := range pod.Spec.Containers {
				Expect(len(c.EnvFrom)).To(BeNumerically(">=", 2), "container %s should have at least 2 envFrom entries", c.Name)
				Expect(c.EnvFrom[0].SecretRef).NotTo(BeNil())
				Expect(c.EnvFrom[0].SecretRef.Name).To(Equal("koolna-env-defaults"))
				Expect(c.EnvFrom[0].SecretRef.Optional).NotTo(BeNil())
				Expect(*c.EnvFrom[0].SecretRef.Optional).To(BeTrue())
				Expect(c.EnvFrom[1].SecretRef.Name).To(Equal(testEnvSecretRef))
			}
		})

		It("should include koolna-env-defaults even without per-workspace secret", func() {
			koolna.Spec.EnvSecretRef = ""
			dotfiles := podspec.DotfilesConfigFromSpec(koolna.Spec)
			pod := podspec.BuildPodSpec(koolna, "vol-test-env-defaults-only", "vol-test-cache", dotfiles, podspec.PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

			for _, c := range pod.Spec.Containers {
				Expect(c.EnvFrom).To(HaveLen(1), "container %s should have 1 envFrom entry", c.Name)
				Expect(c.EnvFrom[0].SecretRef).NotTo(BeNil())
				Expect(c.EnvFrom[0].SecretRef.Name).To(Equal("koolna-env-defaults"))
			}
		})
	})

	Context("SSH public key wiring", func() {
		const resourceName = "test-ssh"

		AfterEach(func() {
			cleanupKoolna(resourceName, "default")
		})

		It("should create a ConfigMap with authorized_keys when sshPublicKey is set", func() {
			pubkey := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest user@host"
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
					SSHPublicKey: pubkey,
				},
			}

			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			cm := &corev1.ConfigMap{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName + "-ssh", Namespace: "default"}, cm)).To(Succeed())
			Expect(cm.Data).To(HaveKeyWithValue("authorized_keys", pubkey+"\n"))
			Expect(cm.Labels).To(HaveKeyWithValue("koolna.buvis.net/name", resourceName))
			Expect(cm.OwnerReferences).To(HaveLen(1))
			Expect(cm.OwnerReferences[0].Name).To(Equal(resourceName))

			pod := &corev1.Pod{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, pod)).To(Succeed())
			sidecar := pod.Spec.Containers[1]
			for _, e := range sidecar.Env {
				Expect(e.Name).NotTo(Equal("KOOLNA_SSH_PUBKEY"))
			}
		})

		It("should delete the ConfigMap when sshPublicKey is cleared", func() {
			pubkey := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest user@host"
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:         "https://github.com/owner/repo",
					Branch:       "main",
					Image:        "ghcr.io/buvis/koolna-base:latest",
					Storage:      resource.MustParse("1Gi"),
					SSHPublicKey: pubkey,
				},
			}
			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			cm := &corev1.ConfigMap{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName + "-ssh", Namespace: "default"}, cm)).To(Succeed())

			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, koolna)).To(Succeed())
			koolna.Spec.SSHPublicKey = ""
			Expect(k8sClient.Update(ctx, koolna)).To(Succeed())

			_, err = reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			err = k8sClient.Get(ctx, types.NamespacedName{Name: resourceName + "-ssh", Namespace: "default"}, cm)
			Expect(errors.IsNotFound(err)).To(BeTrue(), "ConfigMap should be deleted when sshPublicKey is cleared")
		})

		It("should not create ConfigMap when sshPublicKey is empty", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
				},
			}

			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			cm := &corev1.ConfigMap{}
			err = k8sClient.Get(ctx, types.NamespacedName{Name: resourceName + "-ssh", Namespace: "default"}, cm)
			Expect(errors.IsNotFound(err)).To(BeTrue())

			pod := &corev1.Pod{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, pod)).To(Succeed())
			sidecar := pod.Spec.Containers[1]
			for _, e := range sidecar.Env {
				Expect(e.Name).NotTo(Equal("KOOLNA_SSH_PUBKEY"))
			}
		})

		It("should have containerPort 2222 on sidecar", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
				},
			}

			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			pod := &corev1.Pod{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, pod)).To(Succeed())

			sidecar := pod.Spec.Containers[1]
			Expect(sidecar.Ports).To(HaveLen(1))
			Expect(sidecar.Ports[0].ContainerPort).To(Equal(int32(2222)))
		})

		It("should include SSH port on service", func() {
			koolna := &koolnav1alpha1.Koolna{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: "default",
				},
				Spec: koolnav1alpha1.KoolnaSpec{
					Repo:    "https://github.com/owner/repo",
					Branch:  "main",
					Image:   "ghcr.io/buvis/koolna-base:latest",
					Storage: resource.MustParse("1Gi"),
				},
			}

			Expect(k8sClient.Create(ctx, koolna)).To(Succeed())

			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: resourceName, Namespace: "default"},
			})
			Expect(err).NotTo(HaveOccurred())

			svc := &corev1.Service{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: resourceName, Namespace: "default"}, svc)).To(Succeed())
			Expect(svc.Spec.Ports).To(HaveLen(2))

			portMap := map[string]int32{}
			for _, p := range svc.Spec.Ports {
				portMap[p.Name] = p.Port
			}
			Expect(portMap).To(HaveKeyWithValue("http", int32(3000)))
			Expect(portMap).To(HaveKeyWithValue("ssh", int32(2222)))
		})
	})
})
