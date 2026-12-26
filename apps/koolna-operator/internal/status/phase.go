package status

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
)

func ReadyConditionFor(phase koolnav1alpha1.KoolnaPhase) (metav1.ConditionStatus, string, string) {
	switch phase {
	case koolnav1alpha1.KoolnaPhaseRunning:
		return metav1.ConditionTrue, "Running", "Koolna pod is running"
	case koolnav1alpha1.KoolnaPhasePending:
		return metav1.ConditionFalse, "Pending", "Koolna pod is pending"
	case koolnav1alpha1.KoolnaPhasePullingImage:
		return metav1.ConditionFalse, "PullingImage", "kubelet is pulling the image"
	case koolnav1alpha1.KoolnaPhaseSuspended:
		return metav1.ConditionFalse, "Suspended", "Koolna is suspended"
	case koolnav1alpha1.KoolnaPhaseFailed:
		return metav1.ConditionFalse, "Failed", "Koolna pod failed"
	default:
		// Dynamic bootstrap-step phase values (e.g. "Installing dotfiles")
		// flow from the pod annotation; pass them through verbatim.
		return metav1.ConditionFalse, "Bootstrapping", string(phase)
	}
}

func PhaseFromPodStatus(pod *corev1.Pod) koolnav1alpha1.KoolnaPhase {
	switch pod.Status.Phase {
	case corev1.PodRunning:
		allReady := true
		for _, cs := range pod.Status.ContainerStatuses {
			if !cs.Ready {
				allReady = false
				break
			}
		}
		if allReady {
			return koolnav1alpha1.KoolnaPhaseRunning
		}
		if step := pod.Annotations["koolna.buvis.net/bootstrap-step"]; step != "" {
			return koolnav1alpha1.KoolnaPhase(step)
		}
		return koolnav1alpha1.KoolnaPhaseBootstrapping
	case corev1.PodPending:
		if isPullingImage(pod) {
			return koolnav1alpha1.KoolnaPhasePullingImage
		}
		return koolnav1alpha1.KoolnaPhasePending
	case corev1.PodFailed:
		return koolnav1alpha1.KoolnaPhaseFailed
	default:
		return koolnav1alpha1.KoolnaPhasePending
	}
}

// isPullingImage reports whether kubelet is currently pulling the image
// for any (init or main) container. Init containers are checked first
// because koolna-git-clone pulls before the koolna container on a fresh
// node, so its state determines the user-facing phase during that window.
func isPullingImage(pod *corev1.Pod) bool {
	for _, cs := range pod.Status.InitContainerStatuses {
		if containerIsPulling(cs) {
			return true
		}
	}
	for _, cs := range pod.Status.ContainerStatuses {
		if containerIsPulling(cs) {
			return true
		}
	}
	return false
}

// containerIsPulling matches the transient `Waiting.ContainerCreating`
// window with an empty `ImageID`. The Running/Terminated guard prevents
// misclassification when kubelet leaves stale concurrent state fields
// populated (see PRD 00028 Risks: stale-imageID semantics).
func containerIsPulling(cs corev1.ContainerStatus) bool {
	if cs.State.Running != nil || cs.State.Terminated != nil {
		return false
	}
	if cs.State.Waiting == nil || cs.State.Waiting.Reason != "ContainerCreating" {
		return false
	}
	return cs.ImageID == ""
}
