package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

const podInputHashAnnotation = "koolna.buvis.net/pod-input-hash"

// isTransientError reports whether a retry is expected to clear err.
func isTransientError(err error) bool {
	return apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err) || apierrors.IsServerTimeout(err) ||
		apierrors.IsTooManyRequests(err) || apierrors.IsTimeout(err)
}

// podInputHash returns the hex SHA-256 of the inputs that shape the pod.
func podInputHash(koolna *koolnav1alpha1.Koolna, images podImages) string {
	spec := &koolna.Spec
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
		spec.Image, images.GitClone, images.SessionManager,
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
