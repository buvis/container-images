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
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
)

// convergeLimitMemory sets the memory limit of the koolna container; its default request is 512Mi.
func convergeLimitMemory(name, limit string) {
	GinkgoHelper()
	convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) {
		s.Resources.Koolna = &corev1.ResourceRequirements{
			Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(limit)},
		}
	})
}

var _ = Describe("Koolna pod drift delete with a replacement the API server judges", func() {
	DescribeTable("keeps the running pod and returns Invalid for a rejected edit",
		func(name, limit string) {
			DeferCleanup(cleanupKoolna, name, "default")
			old := convergeStart(name, "")
			convergeLimitMemory(name, limit)
			recorder := &podCallRecorder{Client: k8sClient}
			r := convergeReconciler(recorder)

			for range 2 {
				err := convergeRun(r, name)

				Expect(apierrors.IsInvalid(err)).To(BeTrue(), "expected Invalid, got %v", err)
				pod := convergePod(name)
				Expect(pod.UID).To(Equal(old.UID))
				Expect(pod.DeletionTimestamp).To(BeNil())
			}
			Expect(recorder.deletes).To(BeZero())
			Expect(recorder.creates).To(BeZero())
		},
		Entry("limit far below the request", "converge-limit-low", "256Mi"),
		Entry("limit just below the request", "converge-limit-near", "511Mi"),
	)

	It("replaces the pod when the edited limit equals the request", func() {
		const name = "converge-limit-equal"
		DeferCleanup(cleanupKoolna, name, "default")
		old := convergeStart(name, "")
		convergeLimitMemory(name, "512Mi")

		pod := convergeReplace(name, old)

		limit := pod.Spec.Containers[0].Resources.Limits[corev1.ResourceMemory]
		Expect(limit.Cmp(resource.MustParse("512Mi"))).To(BeZero())
	})

	DescribeTable("deletes the drifted pod when the dry run fails with quota Forbidden or AlreadyExists",
		func(name string, injected error) {
			DeferCleanup(cleanupKoolna, name, "default")
			old := convergeStart(name, "")
			convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageTwo })
			recorder := &podCallRecorder{Client: k8sClient, dryRunErr: injected}
			r := convergeReconciler(recorder)

			Expect(convergeRun(r, name)).To(Succeed())

			convergeExpectGoneOrTerminating(name, old.UID)
			Expect(recorder.dryRuns).NotTo(BeEmpty(), "no dry-run create preceded the delete")
			Expect(recorder.dryRuns[0].Name).To(Equal(name))
			Expect(recorder.dryRuns[0].Spec.Containers[0].Image).To(Equal(convergeImageTwo))
			Expect(recorder.creates).To(BeZero())
			Expect(convergeRun(r, name)).To(Succeed())
			Expect(convergePod(name).UID).NotTo(Equal(old.UID))
		},
		Entry("quota Forbidden", "converge-dry-quota", apierrors.NewForbidden(corev1.Resource("pods"),
			"converge-dry-quota", errors.New("exceeded quota: compute"))),
		Entry("AlreadyExists", "converge-dry-exists",
			apierrors.NewAlreadyExists(corev1.Resource("pods"), "converge-dry-exists")),
	)

	It("clears the delete when the dry run succeeds", func() {
		Expect(clearsAfterDelete(nil)).To(BeTrue())
	})

	DescribeTable("keeps the drifted pod and returns the dry run error when the replacement would not clear",
		func(name string, transient bool, injected error) {
			DeferCleanup(cleanupKoolna, name, "default")
			old := convergeStart(name, "")
			before := convergeSeedStatus(name, koolnav1alpha1.KoolnaPhaseRunning, name, "10.0.3.1")
			convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageTwo })
			recorder := &podCallRecorder{Client: k8sClient, dryRunErr: injected}
			r := convergeReconciler(recorder)

			for range 2 {
				Expect(convergeRun(r, name)).To(BeIdenticalTo(injected))

				pod := convergePod(name)
				Expect(pod.UID).To(Equal(old.UID))
				Expect(pod.DeletionTimestamp).To(BeNil())
				status := convergeStatus(name)
				if transient {
					Expect(status.Phase).To(Equal(before.Phase))
					Expect(status.LastError).To(Equal(before.LastError))
				} else {
					Expect(status.Phase).To(Equal(koolnav1alpha1.KoolnaPhaseFailed))
					Expect(status.LastError).To(Equal(injected.Error()))
				}
			}
			Expect(recorder.dryRuns).To(HaveLen(2))
			for _, dryRun := range recorder.dryRuns {
				Expect(dryRun.Name).To(Equal(name))
				Expect(dryRun.Spec.Containers[0].Image).To(Equal(convergeImageTwo))
			}
			Expect(recorder.deletes).To(BeZero())
			Expect(recorder.creates).To(BeZero())
		},
		Entry("LimitRange Forbidden", "converge-keep-limitrange", false,
			apierrors.NewForbidden(corev1.Resource("pods"), "converge-keep-limitrange",
				errors.New("maximum memory usage per Container is 1Gi"))),
		Entry("PodSecurity Forbidden", "converge-keep-podsecurity", false,
			apierrors.NewForbidden(corev1.Resource("pods"), "converge-keep-podsecurity",
				errors.New("violates PodSecurity"))),
		Entry("server timeout", "converge-keep-timeout", true,
			apierrors.NewServerTimeout(corev1.Resource("pods"), "create", 1)),
		Entry("too many requests", "converge-keep-throttled", true,
			apierrors.NewTooManyRequests("slow down", 2)),
		Entry("webhook outage", "converge-keep-webhook", false,
			apierrors.NewInternalError(errors.New("failed calling webhook"))),
		Entry("exceeded quota text without Forbidden", "converge-keep-quotatext", false,
			apierrors.NewBadRequest("exceeded quota: compute")),
		Entry("plain error that only says invalid", "converge-keep-plain", false, errors.New("Pod is invalid")),
	)
})

// convergeBarePod is a minimal pod carrying the name label of the given Koolna.
func convergeBarePod(podName, koolnaName string, owners []metav1.OwnerReference) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:            podName,
			Namespace:       "default",
			Labels:          map[string]string{convergeNameLabel: koolnaName},
			OwnerReferences: owners,
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "other", Image: "busybox:1"}}},
	}
}

var _ = Describe("Koolna pod drift with a foreign labelled pod", func() {
	DescribeTable("replaces only the pod this Koolna controls",
		func(name string, owners func(metav1.OwnerReference) []metav1.OwnerReference) {
			DeferCleanup(cleanupKoolna, name, "default")
			old := convergeStart(name, "")
			ref := metav1.GetControllerOf(old)
			Expect(ref).NotTo(BeNil())
			// Sorts before the Koolna name, so it is listed first.
			foreign := convergeBarePod("aaa-"+name, name, owners(*ref))
			Expect(k8sClient.Create(ctx, foreign)).To(Succeed())
			DeferCleanup(func() {
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, foreign, client.GracePeriodSeconds(0)))).To(Succeed())
			})
			recorder := &podCallRecorder{Client: k8sClient}

			Expect(convergeRun(convergeReconciler(recorder), name)).To(Succeed())
			Expect(recorder.deletes).To(BeZero())
			Expect(convergePod(name).UID).To(Equal(old.UID))

			convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageTwo })
			pod := convergeReplace(name, old)

			Expect(pod.Spec.Containers[0].Image).To(Equal(convergeImageTwo))
			after := convergePod(foreign.Name)
			Expect(after.UID).To(Equal(foreign.UID))
			Expect(after.DeletionTimestamp).To(BeNil())
		},
		Entry("without an owner", "converge-foreign-orphan",
			func(metav1.OwnerReference) []metav1.OwnerReference { return nil }),
		Entry("owned without the controller flag", "converge-foreign-noctrl",
			func(ref metav1.OwnerReference) []metav1.OwnerReference {
				ref.Controller = nil
				return []metav1.OwnerReference{ref}
			}),
		Entry("controlled by an earlier Koolna of the same name", "converge-foreign-stale",
			func(ref metav1.OwnerReference) []metav1.OwnerReference {
				ref.UID = "33333333-3333-3333-3333-333333333333"
				return []metav1.OwnerReference{ref}
			}),
	)
})

var _ = Describe("Koolna pod drift delete racing a same-named replacement", func() {
	It("leaves the newer pod alone", func() {
		const name = "converge-race"
		DeferCleanup(cleanupKoolna, name, "default")
		old := convergeStart(name, "")
		convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageTwo })
		newer := convergeBarePod(name, name, old.OwnerReferences)
		recorder := &podCallRecorder{Client: k8sClient}
		recorder.beforeDelete = func() {
			Expect(k8sClient.Delete(ctx, old.DeepCopy(), client.GracePeriodSeconds(0))).To(Succeed())
			Expect(k8sClient.Create(ctx, newer)).To(Succeed())
		}

		// The reconcile may report the failed precondition or swallow it; only the pod matters.
		_ = convergeRun(convergeReconciler(recorder), name)

		Expect(recorder.deletes).To(Equal(1))
		Expect(recorder.deleteUIDs).To(Equal([]types.UID{old.UID}))
		pod := convergePod(name)
		Expect(pod.UID).To(Equal(newer.UID))
		Expect(pod.UID).NotTo(Equal(old.UID))
		Expect(pod.DeletionTimestamp).To(BeNil())
	})
})
