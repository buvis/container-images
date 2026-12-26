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
	"k8s.io/apimachinery/pkg/api/meta"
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

const convergeQuotaAdvice = "; suspend and resume the Koolna to replace the pod"

// convergeRefusedEdit edits the image and returns a reconciler whose replacement dry run fails with injected.
func convergeRefusedEdit(name string, injected error) (*KoolnaReconciler, *podCallRecorder) {
	GinkgoHelper()
	convergeEdit(name, func(s *koolnav1alpha1.KoolnaSpec) { s.Image = convergeImageTwo })
	recorder := &podCallRecorder{Client: k8sClient, dryRunErr: injected}
	return convergeReconciler(recorder), recorder
}

// convergeExpectRefusal checks the returned error: advice is appended to quota refusals only.
func convergeExpectRefusal(err, injected error, advice string) {
	GinkgoHelper()
	Expect(err).To(MatchError(injected))
	if advice == "" {
		Expect(err.Error()).To(Equal(injected.Error()))
		return
	}
	Expect(apierrors.IsForbidden(err)).To(BeTrue(), "expected Forbidden, got %v", err)
	Expect(err.Error()).To(ContainSubstring("exceeded quota"))
	Expect(err.Error()).To(HaveSuffix(advice))
}

// convergeExpectReported checks that the status describes the kept pod and the refusal.
func convergeExpectReported(name string, err error) koolnav1alpha1.KoolnaStatus {
	GinkgoHelper()
	pod := convergePod(name)
	status := convergeStatus(name)
	Expect(status.PodName).To(Equal(pod.Name))
	Expect(status.IP).To(Equal(pod.Status.PodIP))
	Expect(status.LastError).To(Equal(err.Error()))
	ready := meta.FindStatusCondition(status.Conditions, "Ready")
	Expect(ready).NotTo(BeNil())
	want := metav1.ConditionFalse
	if status.Phase == koolnav1alpha1.KoolnaPhaseRunning {
		want = metav1.ConditionTrue
	}
	Expect(ready.Status).To(Equal(want),
		"Ready=%s disagrees with phase %s", ready.Status, status.Phase)
	return status
}

func convergeSetRunning(name, ip string) {
	GinkgoHelper()
	pod := convergePod(name)
	pod.Status.Phase = corev1.PodRunning
	pod.Status.PodIP = ip
	Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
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

	DescribeTable("deletes the drifted pod when the dry run fails with AlreadyExists",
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
		Entry("AlreadyExists", "converge-dry-exists",
			apierrors.NewAlreadyExists(corev1.Resource("pods"), "converge-dry-exists")),
	)

	DescribeTable("clears the delete only for a successful dry run or AlreadyExists",
		func(dryRunErr error, want bool) {
			Expect(clearsAfterDelete(dryRunErr)).To(Equal(want))
		},
		Entry("success", nil, true),
		Entry("AlreadyExists", apierrors.NewAlreadyExists(corev1.Resource("pods"), "one"), true),
		Entry("quota Forbidden",
			apierrors.NewForbidden(corev1.Resource("pods"), "two", errors.New("exceeded quota: compute")), false),
		Entry("plain error that only says already exists", errors.New(`pods "three" already exists`), false),
	)

	DescribeTable("keeps the drifted pod and returns the dry run error when the replacement would not clear",
		func(name string, transient bool, advice string, injected error) {
			DeferCleanup(cleanupKoolna, name, "default")
			old := convergeStart(name, "")
			before := convergeSeedStatus(name, koolnav1alpha1.KoolnaPhaseRunning, "stale-pod", "10.0.3.1")
			r, recorder := convergeRefusedEdit(name, injected)

			for range 2 {
				err := convergeRun(r, name)

				convergeExpectRefusal(err, injected, advice)
				pod := convergePod(name)
				Expect(pod.UID).To(Equal(old.UID))
				Expect(pod.DeletionTimestamp).To(BeNil())
				if transient {
					Expect(convergeStatus(name)).To(Equal(before))
					continue
				}
				// The kept pod is still Pending, so it is neither Failed nor Running.
				status := convergeExpectReported(name, err)
				Expect(status.Phase).NotTo(Equal(koolnav1alpha1.KoolnaPhaseFailed))
				Expect(status.Phase).NotTo(Equal(koolnav1alpha1.KoolnaPhaseRunning))
			}
			Expect(recorder.dryRuns).To(HaveLen(2))
			for _, dryRun := range recorder.dryRuns {
				Expect(dryRun.Name).To(Equal(name))
				Expect(dryRun.Spec.Containers[0].Image).To(Equal(convergeImageTwo))
			}
			Expect(recorder.deletes).To(BeZero())
			Expect(recorder.creates).To(BeZero())
		},
		Entry("quota Forbidden", "converge-dry-quota", false, convergeQuotaAdvice,
			apierrors.NewForbidden(corev1.Resource("pods"), "converge-dry-quota",
				errors.New("exceeded quota: compute"))),
		Entry("LimitRange Forbidden", "converge-keep-limitrange", false, "",
			apierrors.NewForbidden(corev1.Resource("pods"), "converge-keep-limitrange",
				errors.New("maximum memory usage per Container is 1Gi"))),
		Entry("PodSecurity Forbidden", "converge-keep-podsecurity", false, "",
			apierrors.NewForbidden(corev1.Resource("pods"), "converge-keep-podsecurity",
				errors.New("violates PodSecurity"))),
		Entry("server timeout", "converge-keep-timeout", true, "",
			apierrors.NewServerTimeout(corev1.Resource("pods"), "create", 1)),
		Entry("too many requests", "converge-keep-throttled", true, "",
			apierrors.NewTooManyRequests("slow down", 2)),
		Entry("webhook outage", "converge-keep-webhook", false, "",
			apierrors.NewInternalError(errors.New("failed calling webhook"))),
		Entry("exceeded quota text without Forbidden", "converge-keep-quotatext", false, "",
			apierrors.NewBadRequest("exceeded quota: compute")),
		Entry("plain error that only says invalid", "converge-keep-plain", false, "", errors.New("Pod is invalid")),
	)

	DescribeTable("reports a kept running pod as Running and Ready",
		func(name, ip, advice string, injected error) {
			DeferCleanup(cleanupKoolna, name, "default")
			old := convergeStart(name, "")
			convergeSetRunning(name, ip)
			r, recorder := convergeRefusedEdit(name, injected)

			err := convergeRun(r, name)

			convergeExpectRefusal(err, injected, advice)
			Expect(convergePod(name).UID).To(Equal(old.UID))
			status := convergeExpectReported(name, err)
			Expect(status.Phase).To(Equal(koolnav1alpha1.KoolnaPhaseRunning))
			Expect(status.IP).To(Equal(ip))
			Expect(meta.IsStatusConditionTrue(status.Conditions, "Ready")).To(BeTrue())
			Expect(recorder.deletes).To(BeZero())
			Expect(recorder.creates).To(BeZero())
		},
		Entry("under a quota refusal", "converge-run-quota", "10.0.4.1", convergeQuotaAdvice,
			apierrors.NewForbidden(corev1.Resource("pods"), "converge-run-quota",
				errors.New("exceeded quota: memory"))),
		Entry("under a LimitRange refusal", "converge-run-limitrange", "10.0.4.2", "",
			apierrors.NewForbidden(corev1.Resource("pods"), "converge-run-limitrange",
				errors.New("maximum cpu usage per Container is 2"))),
	)

	It("still restores a deleted Service when the replacement is refused", func() {
		const name = "converge-refused-svc"
		want := convergeStartService(name)
		Expect(k8sClient.Delete(ctx, want.DeepCopy())).To(Succeed())
		injected := apierrors.NewForbidden(corev1.Resource("pods"), name, errors.New("violates PodSecurity"))
		r, recorder := convergeRefusedEdit(name, injected)

		err := convergeRun(r, name)

		convergeExpectRefusal(err, injected, "")
		got := convergeService(name)
		Expect(got.UID).NotTo(Equal(want.UID))
		Expect(got.Spec.Selector).To(Equal(want.Spec.Selector))
		Expect(got.Spec.Ports).To(ConsistOf(want.Spec.Ports))
		Expect(got.OwnerReferences).To(Equal(want.OwnerReferences))
		Expect(recorder.deletes).To(BeZero())
	})

	It("marks the Koolna Failed when a refusal meets a foreign Service", func() {
		const name = "converge-refused-foreign"
		own := convergeStartService(name)
		Expect(k8sClient.Delete(ctx, own)).To(Succeed())
		Expect(k8sClient.Create(ctx, &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       corev1.ServiceSpec{Ports: []corev1.ServicePort{{Name: "web", Port: 8081}}},
		})).To(Succeed())
		old := convergePod(name)
		convergeSetRunning(name, "10.0.5.1")
		convergeSeedStatus(name, koolnav1alpha1.KoolnaPhaseRunning, name, "10.0.5.1")
		r, recorder := convergeRefusedEdit(name, apierrors.NewForbidden(corev1.Resource("pods"), name,
			errors.New("exceeded quota: compute")))

		err := convergeRun(r, name)

		Expect(err).To(MatchError(ContainSubstring("is not controlled by this Koolna")))
		status := convergeStatus(name)
		Expect(status.Phase).To(Equal(koolnav1alpha1.KoolnaPhaseFailed))
		Expect(status.PodName).To(BeEmpty())
		Expect(status.IP).To(BeEmpty())
		Expect(meta.IsStatusConditionTrue(status.Conditions, "Ready")).To(BeFalse())
		Expect(convergePod(name).UID).To(Equal(old.UID))
		Expect(recorder.deletes).To(BeZero())
	})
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
