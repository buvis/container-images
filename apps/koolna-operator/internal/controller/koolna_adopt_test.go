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
	"maps"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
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
// hash added to its annotations and no pod delete or create sent.
func convergeExpectAdopted(name string, old *corev1.Pod) *corev1.Pod {
	GinkgoHelper()
	want := adoptAnnotations(old)
	want[convergeHashKey] = convergeExpectedHash(name)
	recorder := &podCallRecorder{Client: k8sClient}

	Expect(convergeRun(convergeReconciler(recorder), name)).To(Succeed())

	Expect(recorder.deletes).To(BeZero(), "an adopted pod must not be deleted")
	Expect(recorder.creates).To(BeZero())
	Expect(recorder.dryRuns).To(BeEmpty())
	pod := convergePod(name)
	Expect(pod.UID).To(Equal(old.UID))
	Expect(pod.DeletionTimestamp).To(BeNil())
	Expect(pod.Annotations).To(Equal(want))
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

// adoptRunStale reconciles with a client that changes the pod in the API server after the
// reconciler has read it and just before its first pod patch arrives.
func adoptRunStale(name string, change func(annotations map[string]string)) error {
	GinkgoHelper()
	base, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	changed := false
	racing := interceptor.NewClient(base, interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if _, ok := obj.(*corev1.Pod); ok && !changed {
				changed = true
				pod := convergePod(name)
				pod.Annotations = adoptAnnotations(pod)
				change(pod.Annotations)
				Expect(k8sClient.Update(ctx, pod)).To(Succeed())
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
	result := convergeRun(convergeReconciler(racing), name)
	Expect(changed).To(BeTrue(), "the reconciler never patched the pod")
	return result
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

	It("keeps unrelated annotations", func() {
		old := adoptStart(name, func(pod *corev1.Pod) {
			pod.Annotations["team"] = "platform"
			pod.Annotations["example.com/note"] = "keep me"
			pod.Annotations["example.com/empty"] = ""
		})

		pod := convergeExpectAdopted(name, old)

		Expect(pod.Annotations).To(HaveKeyWithValue("team", "platform"))
		Expect(pod.Annotations).To(HaveKeyWithValue("example.com/note", "keep me"))
		Expect(pod.Annotations).To(HaveKeyWithValue("example.com/empty", ""))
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

	It("does not write a hash to a pod it does not control", func() {
		old := adoptStart(name, func(pod *corev1.Pod) { pod.OwnerReferences = nil })

		Expect(convergeRun(convergeReconciler(k8sClient), name)).NotTo(Succeed())

		pod := convergePod(name)
		Expect(pod.UID).To(Equal(old.UID))
		Expect(pod.Annotations).NotTo(HaveKey(convergeHashKey))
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
})
