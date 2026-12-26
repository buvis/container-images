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
	"maps"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
)

// adoptAnnotations returns a copy of the pod's annotations that is safe to write to.
func adoptAnnotations(pod *corev1.Pod) map[string]string {
	annotations := map[string]string{}
	maps.Copy(annotations, pod.Annotations)
	return annotations
}

// convergeExpectAdopted reconciles once and checks that old is kept, with the current
// hash added to its annotations and no pod delete or create sent. The reconciler has newer
// default images than the pod, so a rewrite of the pod's images shows up in its spec.
func convergeExpectAdopted(name string, old *corev1.Pod) *corev1.Pod {
	GinkgoHelper()
	want := adoptAnnotations(old)
	want[convergeHashKey] = convergeExpectedHash(name)
	recorder := &podCallRecorder{Client: k8sClient}
	r := convergeReconciler(recorder)
	r.GitCloneImage = "ghcr.io/buvis/koolna-git-clone:next@sha256:" + strings.Repeat("b", 64)
	r.SessionManagerImage = "ghcr.io/buvis/koolna-session-manager:next@sha256:" + strings.Repeat("c", 64)

	Expect(convergeRun(r, name)).To(Succeed())

	Expect(recorder.deletes).To(BeZero(), "an adopted pod must not be deleted")
	Expect(recorder.creates).To(BeZero())
	Expect(recorder.dryRuns).To(BeEmpty())
	pod := convergePod(name)
	Expect(pod.UID).To(Equal(old.UID))
	Expect(pod.DeletionTimestamp).To(BeNil())
	Expect(pod.Annotations).To(Equal(want))
	Expect(pod.Labels).To(Equal(old.Labels))
	Expect(pod.OwnerReferences).To(Equal(old.OwnerReferences))
	Expect(pod.Spec).To(Equal(old.Spec))
	return pod
}

// adoptStart creates a Koolna with its pod, removes the hash and applies edit to the pod.
func adoptStart(name string, edit func(*corev1.Pod)) *corev1.Pod {
	GinkgoHelper()
	pod := convergeStart(name, "")
	Expect(pod.Annotations[convergeHashKey]).NotTo(BeEmpty())
	delete(pod.Annotations, convergeHashKey)
	if edit != nil {
		edit(pod)
	}
	Expect(k8sClient.Update(ctx, pod)).To(Succeed())
	return pod
}

// adoptRelease removes the finalizers of the pod, if there is one.
func adoptRelease(name string) {
	GinkgoHelper()
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}}
	patch := client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"finalizers":null}}`))
	Expect(client.IgnoreNotFound(k8sClient.Patch(ctx, pod, patch))).To(Succeed())
}

// adoptRunPatch reconciles with a client that calls onPatch ahead of each pod patch and
// fails the patch with the error that onPatch returns.
func adoptRunPatch(name string, onPatch func(attempt int) error) error {
	GinkgoHelper()
	base, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	attempts := 0
	intercepted := interceptor.NewClient(base, interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if _, ok := obj.(*corev1.Pod); ok {
				attempts++
				if err := onPatch(attempts); err != nil {
					return err
				}
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
	result := convergeRun(convergeReconciler(intercepted), name)
	Expect(attempts).To(BeNumerically(">", 0), "the reconciler never patched the pod")
	return result
}

// adoptRunStale reconciles with a client that changes the pod in the API server after the
// reconciler has read it and just before its first pod patch arrives.
func adoptRunStale(name string, change func(annotations map[string]string)) error {
	GinkgoHelper()
	return adoptRunPatch(name, func(attempt int) error {
		if attempt > 1 {
			return nil
		}
		pod := convergePod(name)
		pod.Annotations = adoptAnnotations(pod)
		change(pod.Annotations)
		return k8sClient.Update(ctx, pod)
	})
}

var _ = Describe("Koolna pod adoption", func() {
	const name = "converge-adopt"

	AfterEach(func() {
		cleanupKoolna(name, "default")
	})

	It("restores a lost hash on the same pod and then leaves the pod alone", func() {
		old := adoptStart(name, nil)

		adopted := convergeExpectAdopted(name, old)

		convergeReconcile(name)
		Expect(convergePod(name).ResourceVersion).To(Equal(adopted.ResourceVersion))
	})

	It("adopts a pod that has lost all its annotations", func() {
		old := adoptStart(name, func(pod *corev1.Pod) { pod.Annotations = nil })

		convergeExpectAdopted(name, old)
	})

	It("adopts a running pod and reports it in the status", func() {
		old := adoptStart(name, nil)
		old.Status.Phase = corev1.PodRunning
		Expect(k8sClient.Status().Update(ctx, old)).To(Succeed())
		convergeSeedStatus(name, koolnav1alpha1.KoolnaPhasePending, "stale-pod", "10.0.0.9")

		pod := convergeExpectAdopted(name, old)

		status := convergeStatus(name)
		Expect(status.PodName).To(Equal(pod.Name))
		Expect(status.Phase).NotTo(BeElementOf(
			koolnav1alpha1.KoolnaPhase(""), koolnav1alpha1.KoolnaPhasePending, koolnav1alpha1.KoolnaPhaseFailed))
	})

	It("keeps unrelated annotations, labels and owners", func() {
		old := adoptStart(name, func(pod *corev1.Pod) {
			pod.Annotations["team"] = "platform"
			pod.Annotations["example.com/note"] = "keep me"
			pod.Annotations["example.com/empty"] = ""
			metav1.SetMetaDataLabel(&pod.ObjectMeta, "team", "platform")
			pod.OwnerReferences = append(pod.OwnerReferences, metav1.OwnerReference{
				APIVersion: "v1", Kind: "ConfigMap", Name: "co-owner", UID: "33333333-3333-3333-3333-333333333333",
			})
		})

		pod := convergeExpectAdopted(name, old)

		Expect(pod.Annotations).To(HaveKeyWithValue("team", "platform"))
		Expect(pod.Annotations).To(HaveKeyWithValue("example.com/note", "keep me"))
		Expect(pod.Annotations).To(HaveKeyWithValue("example.com/empty", ""))
		Expect(pod.Labels).To(HaveKeyWithValue("team", "platform"))
		Expect(pod.OwnerReferences).To(HaveLen(2))
	})

	It("records the hash of the current spec and replaces the pod on the next edit", func() {
		old := adoptStart(name, nil)
		first := convergeExpectedHash(name)
		convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageTwo })

		adopted := convergeExpectAdopted(name, old)

		Expect(adopted.Annotations[convergeHashKey]).NotTo(Equal(first))
		convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageOne })
		Expect(convergeReplace(name, adopted).Annotations).To(HaveKeyWithValue(convergeHashKey, first))
	})
})

var _ = Describe("Koolna pod adoption of a pod that must not be kept", func() {
	const name = "converge-adopt-not"

	AfterEach(func() {
		adoptRelease(name)
		cleanupKoolna(name, "default")
	})

	DescribeTable("writes no hash to a pod that this Koolna does not control",
		func(owners func(metav1.OwnerReference) []metav1.OwnerReference) {
			old := adoptStart(name, func(pod *corev1.Pod) {
				Expect(pod.OwnerReferences).To(HaveLen(1))
				pod.OwnerReferences = owners(pod.OwnerReferences[0])
			})

			Expect(convergeRun(convergeReconciler(k8sClient), name)).NotTo(Succeed())

			pod := convergePod(name)
			Expect(pod.UID).To(Equal(old.UID))
			Expect(pod.Annotations).NotTo(HaveKey(convergeHashKey))
			Expect(pod.OwnerReferences).To(Equal(old.OwnerReferences))
		},
		Entry("without owner references",
			func(metav1.OwnerReference) []metav1.OwnerReference { return nil }),
		Entry("controlled by an earlier Koolna of the same name",
			func(ref metav1.OwnerReference) []metav1.OwnerReference {
				ref.UID = "22222222-2222-2222-2222-222222222222"
				return []metav1.OwnerReference{ref}
			}),
		Entry("owned by this Koolna without the controller flag",
			func(ref metav1.OwnerReference) []metav1.OwnerReference {
				ref.Controller = nil
				return []metav1.OwnerReference{ref}
			}),
	)

	It("deletes a pod without a hash when the Koolna is suspended", func() {
		adoptStart(name, nil)
		convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Suspended = true })

		convergeReconcile(name)
		convergeReconcile(name)

		convergeExpectNoPod(name)
	})

	It("leaves a terminating pod untouched and replaces it once it is gone", func() {
		old := adoptStart(name, func(pod *corev1.Pod) { pod.Finalizers = []string{convergeFinalizer} })
		Expect(k8sClient.Delete(ctx, old)).To(Succeed())
		terminating := convergePod(name)
		Expect(terminating.DeletionTimestamp).NotTo(BeNil())

		convergeReconcile(name)

		pod := convergePod(name)
		Expect(pod.UID).To(Equal(old.UID))
		Expect(pod.ResourceVersion).To(Equal(terminating.ResourceVersion))
		Expect(pod.Annotations).NotTo(HaveKey(convergeHashKey))

		adoptRelease(name)
		convergeExpectNoPod(name)
		convergeReconcile(name)
		fresh := convergePod(name)
		Expect(fresh.UID).NotTo(Equal(old.UID))
		Expect(fresh.Annotations).To(HaveKeyWithValue(convergeHashKey, convergeExpectedHash(name)))
	})
})

var _ = Describe("Koolna pod adoption with a rejected patch", func() {
	const name = "converge-adopt-reject"

	AfterEach(func() {
		cleanupKoolna(name, "default")
	})

	DescribeTable("returns a conflict and writes no hash when the pod changed after it was read",
		func(change func(annotations map[string]string)) {
			old := adoptStart(name, nil)
			want := adoptAnnotations(old)
			change(want)

			err := adoptRunStale(name, change)

			Expect(apierrors.IsConflict(err)).To(BeTrue(), "expected a conflict, got err=%v", err)
			pod := convergePod(name)
			Expect(pod.UID).To(Equal(old.UID))
			Expect(pod.DeletionTimestamp).To(BeNil())
			Expect(pod.Annotations).To(Equal(want))
		},
		Entry("by an unrelated annotation", func(a map[string]string) { a["team"] = "platform" }),
		Entry("by another writer of the hash", func(a map[string]string) { a[convergeHashKey] = "newer" }),
	)

	It("returns a patch error that is not a conflict and keeps the pod without a hash", func() {
		old := adoptStart(name, nil)
		forbidden := apierrors.NewForbidden(corev1.Resource("pods"), name, errors.New("patch denied"))

		err := adoptRunPatch(name, func(int) error { return forbidden })

		Expect(err).To(MatchError(forbidden))
		pod := convergePod(name)
		Expect(pod.UID).To(Equal(old.UID))
		Expect(pod.DeletionTimestamp).To(BeNil())
		Expect(pod.Annotations).To(Equal(old.Annotations))
		Expect(pod.Annotations).NotTo(HaveKey(convergeHashKey))
	})

	It("leaves a pod that vanished before the patch to the next reconcile", func() {
		old := adoptStart(name, nil)

		Expect(adoptRunPatch(name, func(int) error { return k8sClient.Delete(ctx, old) })).To(Succeed())

		convergeExpectNoPod(name)
		convergeReconcile(name)
		fresh := convergePod(name)
		Expect(fresh.UID).NotTo(Equal(old.UID))
		Expect(fresh.Annotations).To(HaveKeyWithValue(convergeHashKey, convergeExpectedHash(name)))
	})
})
