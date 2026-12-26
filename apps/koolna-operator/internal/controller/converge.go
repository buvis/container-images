package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
	"github.com/buvis/koolna-operator/internal/podspec"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

const podInputHashAnnotation = "koolna.buvis.net/pod-input-hash"

// isTransientError reports whether a retry is expected to clear err.
func isTransientError(err error) bool {
	return apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err) || apierrors.IsServerTimeout(err) ||
		apierrors.IsTooManyRequests(err) || apierrors.IsTimeout(err)
}

// listPods returns the pods labelled with this Koolna's name.
func (r *KoolnaReconciler) listPods(ctx context.Context, koolna *koolnav1alpha1.Koolna) (*corev1.PodList, error) {
	pods := &corev1.PodList{}
	err := r.List(ctx, pods,
		client.InNamespace(koolna.Namespace),
		client.MatchingLabels{"koolna.buvis.net/name": koolna.Name},
	)
	return pods, err
}

// controlledPod returns the pod this Koolna controls, or nil.
func controlledPod(pods []corev1.Pod, koolna *koolnav1alpha1.Koolna) *corev1.Pod {
	for i := range pods {
		if metav1.IsControlledBy(&pods[i], koolna) {
			return &pods[i]
		}
	}
	return nil
}

func (r *KoolnaReconciler) resolvePodImages(koolna *koolnav1alpha1.Koolna) (podspec.PodImages, error) {
	gitCloneImage, err := r.resolveGitCloneImage(koolna)
	if err != nil {
		return podspec.PodImages{}, err
	}
	sessionManagerImage, err := r.resolveSessionManagerImage(koolna)
	if err != nil {
		return podspec.PodImages{}, err
	}
	return podspec.PodImages{GitClone: gitCloneImage, SessionManager: sessionManagerImage}, nil
}

// adoptPod records hash on a running pod that has none, instead of replacing it.
// It returns nil when the pod is already gone.
func (r *KoolnaReconciler) adoptPod(ctx context.Context, koolna *koolnav1alpha1.Koolna, pod *corev1.Pod, hash string) (*corev1.Pod, error) {
	// The lock rejects a stale read, which could overwrite a hash written since.
	patch := client.MergeFromWithOptions(pod.DeepCopy(), client.MergeFromWithOptimisticLock{})
	metav1.SetMetaDataAnnotation(&pod.ObjectMeta, podInputHashAnnotation, hash)
	if err := r.Patch(ctx, pod, patch); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	logf.FromContext(ctx).Info("adopted pod without an input hash", "koolna", koolna.Name, "pod", pod.Name)
	return pod, nil
}

// clearsAfterDelete reports whether a dry-run result still allows the create once the old pod is gone.
func clearsAfterDelete(err error) bool {
	return err == nil || apierrors.IsAlreadyExists(err)
}

// deleteDriftedPod deletes pod only if the dry run of replacement succeeds or
// fails in a way the delete itself clears. refused reports that the dry run did
// not clear, so pod is kept and err says why.
func (r *KoolnaReconciler) deleteDriftedPod(ctx context.Context, pod, replacement *corev1.Pod) (refused bool, err error) {
	// Only a refusal that the delete clears (name taken) may cost the running pod.
	if err := r.Create(ctx, replacement.DeepCopy(), client.DryRunAll); !clearsAfterDelete(err) {
		// Quota and other refusals are both Forbidden, so only the message tells them apart.
		if apierrors.IsForbidden(err) && strings.Contains(err.Error(), "exceeded quota") {
			err = fmt.Errorf("%w; suspend and resume the Koolna to replace the pod", err)
		}
		return true, err
	}
	return false, client.IgnoreNotFound(r.Delete(ctx, pod, client.Preconditions{UID: &pod.UID}))
}

// podInputHash returns the hex SHA-256 of the spec fields that shape the pod.
// Operator defaults are not inputs, so a new default image restarts nothing.
// A new hashed field needs omitempty so that unset keeps the old hash, and a
// CRD default on a hashed field restarts environments.
func podInputHash(koolna *koolnav1alpha1.Koolna) string {
	spec := &koolna.Spec
	// Trimmed and empty when unset, matching the override rule of resolveImage.
	var gitClone, sessionManager string
	if images := spec.Images; images != nil {
		if images.GitClone != nil {
			gitClone = strings.TrimSpace(*images.GitClone)
		}
		if images.SessionManager != nil {
			sessionManager = strings.TrimSpace(*images.SessionManager)
		}
	}
	// Marshalling these types cannot fail, and map keys are sorted.
	data, _ := json.Marshal(struct {
		Image, GitClone, SessionManager               string
		Repo, Branch, GitSecretRef, EnvSecretRef      string
		DotfilesRepo, DotfilesMethod, DotfilesBareDir string
		DotfilesCommand, InitCommand                  string
		Shell, SSHPublicKey                           string
		RunAsUser                                     *int64
		KoolnaResources, SessionManagerResources      *corev1.ResourceRequirements
	}{
		spec.Image, gitClone, sessionManager,
		spec.Repo, spec.Branch, spec.GitSecretRef, spec.EnvSecretRef,
		spec.DotfilesRepo, spec.DotfilesMethod, spec.DotfilesBareDir,
		spec.DotfilesCommand, spec.InitCommand,
		spec.Shell, spec.SSHPublicKey,
		spec.RunAsUser,
		spec.Resources.Koolna, spec.Resources.SessionManager,
	})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
