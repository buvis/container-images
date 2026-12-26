package controller

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

type hashInputChange struct {
	name   string
	change func(*koolnav1alpha1.Koolna)
}

func hashFixtureResources(cpu, memory string) *corev1.ResourceRequirements {
	list := func() corev1.ResourceList {
		return corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(cpu),
			corev1.ResourceMemory: resource.MustParse(memory),
		}
	}
	return &corev1.ResourceRequirements{Requests: list(), Limits: list()}
}

// hashFixture returns equal but independently allocated inputs on every call.
func hashFixture() *koolnav1alpha1.Koolna {
	uid := int64(1000)
	return &koolnav1alpha1.Koolna{Spec: koolnav1alpha1.KoolnaSpec{
		Image: "ghcr.io/buvis/koolna-base:v1", Repo: "https://github.com/buvis/one", Branch: "master",
		GitSecretRef: "git-creds", EnvSecretRef: "env-vars",
		DotfilesRepo: "https://github.com/buvis/dotfiles", DotfilesMethod: "bare-git",
		DotfilesBareDir: ".buvis", DotfilesCommand: "make install", InitCommand: "make init",
		Shell: "/bin/bash", SSHPublicKey: "ssh-ed25519 AAAA one", RunAsUser: &uid,
		Resources: koolnav1alpha1.KoolnaResources{
			Koolna:         hashFixtureResources("1", "1Gi"),
			SessionManager: hashFixtureResources("100m", "128Mi"),
		},
		Images: &koolnav1alpha1.KoolnaImages{
			GitClone:       ptrString(validGitCloneEnv),
			SessionManager: ptrString(validSessionManagerEnv),
		},
	}}
}

func hashInputChanges() []hashInputChange {
	type K = koolnav1alpha1.Koolna
	return []hashInputChange{
		{"image", func(k *K) { k.Spec.Image += "0" }},
		{"git-clone image", func(k *K) { *k.Spec.Images.GitClone += "0" }},
		{"session-manager image", func(k *K) { *k.Spec.Images.SessionManager += "0" }},
		{"repo", func(k *K) { k.Spec.Repo += testSuffix }},
		{"branch", func(k *K) { k.Spec.Branch += testSuffix }},
		{"git secret ref", func(k *K) { k.Spec.GitSecretRef += testSuffix }},
		{"env secret ref", func(k *K) { k.Spec.EnvSecretRef = "" }},
		{"dotfiles repo", func(k *K) { k.Spec.DotfilesRepo += testSuffix }},
		{"dotfiles method", func(k *K) { k.Spec.DotfilesMethod = "command" }},
		{"dotfiles bare dir", func(k *K) { k.Spec.DotfilesBareDir += testSuffix }},
		{"dotfiles command", func(k *K) { k.Spec.DotfilesCommand += " all" }},
		{"init command", func(k *K) { k.Spec.InitCommand += " all" }},
		{"shell", func(k *K) { k.Spec.Shell = "/bin/zsh" }},
		{"ssh public key", func(k *K) { k.Spec.SSHPublicKey = "ssh-ed25519 AAAA two" }},
		{"run-as user", func(k *K) { *k.Spec.RunAsUser = 1001 }},
		{"koolna resource limit", func(k *K) {
			k.Spec.Resources.Koolna.Limits[corev1.ResourceMemory] = resource.MustParse("2Gi")
		}},
		{"session-manager resource request", func(k *K) {
			k.Spec.Resources.SessionManager.Requests[corev1.ResourceMemory] = resource.MustParse("256Mi")
		}},
	}
}

func TestPodInputHash_ChangesWithEachInput(t *testing.T) {
	base := podInputHash(hashFixture())
	if !sha256Hex.MatchString(base) {
		t.Fatalf("hash %q is not lowercase hex SHA-256", base)
	}
	for range 20 {
		if got := podInputHash(hashFixture()); got != base {
			t.Fatalf("hash of equal inputs is unstable: %q then %q", base, got)
		}
	}
	seen := map[string]string{base: "unchanged"}
	for _, tc := range hashInputChanges() {
		t.Run(tc.name, func(t *testing.T) {
			changed := hashFixture()
			tc.change(changed)
			got := podInputHash(changed)
			if other, dup := seen[got]; dup {
				t.Errorf("changing %s gave the same hash as %s", tc.name, other)
			}
			seen[got] = tc.name
		})
	}
}

func TestPodInputHash_DistinguishesWhichFieldHoldsAValue(t *testing.T) {
	type K = koolnav1alpha1.Koolna
	cases := []hashInputChange{
		{"repo/branch boundary", func(k *K) {
			k.Spec.Repo, k.Spec.Branch = k.Spec.Repo+"m", "aster"
		}},
		{"swapped secret refs", func(k *K) {
			k.Spec.GitSecretRef, k.Spec.EnvSecretRef = k.Spec.EnvSecretRef, k.Spec.GitSecretRef
		}},
		{"swapped sidecar images", func(k *K) {
			i := k.Spec.Images
			i.GitClone, i.SessionManager = i.SessionManager, i.GitClone
		}},
		{"swapped container resources", func(k *K) {
			r := &k.Spec.Resources
			r.Koolna, r.SessionManager = r.SessionManager, r.Koolna
		}},
		{"unset run-as user is not defaulted to 1000", func(k *K) {
			k.Spec.RunAsUser = nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			koolna := hashFixture()
			base := podInputHash(koolna)
			tc.change(koolna)
			if got := podInputHash(koolna); got == base {
				t.Errorf("%s did not change the hash", tc.name)
			}
		})
	}
}

func TestPodInputHash_HashesAnEmptySpec(t *testing.T) {
	empty := podInputHash(&koolnav1alpha1.Koolna{})
	if !sha256Hex.MatchString(empty) {
		t.Fatalf("hash %q is not lowercase hex SHA-256", empty)
	}
	if empty == podInputHash(hashFixture()) {
		t.Error("empty and populated inputs share a hash")
	}
}

func TestPodInputHash_EmptyOverrideEqualsNoOverride(t *testing.T) {
	hashWith := func(images *koolnav1alpha1.KoolnaImages) string {
		koolna := hashFixture()
		koolna.Spec.Images = images
		return podInputHash(koolna)
	}
	type I = koolnav1alpha1.KoolnaImages
	none := hashWith(nil)
	for name, images := range map[string]*I{
		"nil fields":             {},
		"empty values":           {GitClone: ptrString(""), SessionManager: ptrString("")},
		"blank values":           {GitClone: ptrString("  "), SessionManager: ptrString("  ")},
		"empty git-clone only":   {GitClone: ptrString("")},
		"blank session-mgr only": {SessionManager: ptrString("  ")},
	} {
		if got := hashWith(images); got != none {
			t.Errorf("%s: hash %q differs from no spec.images %q", name, got, none)
		}
	}
	gitClone := hashWith(&I{GitClone: ptrString(validGitCloneEnv)})
	sessionManager := hashWith(&I{SessionManager: ptrString(validSessionManagerEnv)})
	if gitClone == none || sessionManager == none || gitClone == sessionManager {
		t.Errorf("pinned overrides not distinct: none %q, git-clone %q, session-manager %q", none, gitClone, sessionManager)
	}
	padded := hashWith(&I{GitClone: ptrString(" \t" + validGitCloneEnv + "\n ")})
	if padded != gitClone {
		t.Errorf("surrounding whitespace changed the hash: %q to %q", gitClone, padded)
	}
}

func TestPodInputHash_IgnoresExcludedFields(t *testing.T) {
	type K = koolnav1alpha1.Koolna
	size := resource.MustParse("20Gi")
	cases := []hashInputChange{
		{"spec.storage", func(k *K) { k.Spec.Storage = size }},
		{"spec.cacheSize", func(k *K) { k.Spec.CacheSize = &size }},
		{"spec.cacheStorageClass", func(k *K) { k.Spec.CacheStorageClass = ptrString("fast") }},
		{"spec.suspended", func(k *K) { k.Spec.Suspended = true }},
		{"spec.deletionPolicy", func(k *K) {
			k.Spec.DeletionPolicy = koolnav1alpha1.DeletionPolicyRetain
		}},
		{"status", func(k *K) { k.Status.Phase = koolnav1alpha1.KoolnaPhaseRunning }},
		{"metadata", func(k *K) {
			k.Name, k.Generation = "other", 7
			k.Annotations = map[string]string{"a": "b"}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			koolna := hashFixture()
			base := podInputHash(koolna)
			tc.change(koolna)
			if got := podInputHash(koolna); got != base {
				t.Errorf("changing %s changed the hash: %q to %q", tc.name, base, got)
			}
		})
	}
}

func TestPodInputHashAnnotation_UsesTheKoolnaKey(t *testing.T) {
	if want := "koolna.buvis.net/pod-input-hash"; podInputHashAnnotation != want {
		t.Errorf("annotation key = %q, want %q", podInputHashAnnotation, want)
	}
}

func TestIsTransientError(t *testing.T) {
	pods := schema.GroupResource{Resource: "pods"}
	claims := schema.GroupResource{Resource: "persistentvolumeclaims"}
	cause := errors.New("object has been modified")
	transient := map[string]error{
		"conflict":          apierrors.NewConflict(pods, "one", cause),
		"already exists":    apierrors.NewAlreadyExists(claims, "two"),
		"server timeout":    apierrors.NewServerTimeout(pods, "create", 1),
		"too many requests": apierrors.NewTooManyRequests("slow down", 2),
		"timeout":           apierrors.NewTimeoutError("took too long", 3),
	}
	for name, err := range transient {
		wrapped := fmt.Errorf("reconcile pod: %w", fmt.Errorf("create: %w", err))
		joined := errors.Join(errors.New("first failure"), err)
		for form, candidate := range map[string]error{"bare": err, "wrapped": wrapped, "joined": joined} {
			if !isTransientError(candidate) {
				t.Errorf("%s %s error is not transient: %v", form, name, candidate)
			}
		}
	}

	terminal := map[string]error{
		"nil":       nil,
		"plain":     fmt.Errorf("boom"),
		"lookalike": fmt.Errorf("conflict: already exists, timeout, too many requests"),
		"flattened": fmt.Errorf("create: %v", apierrors.NewConflict(pods, "one", cause)),
		"invalid":   apierrors.NewInvalid(schema.GroupKind{Kind: "Pod"}, "one", nil),
		"not found": apierrors.NewNotFound(pods, "one"),
		"forbidden": apierrors.NewForbidden(pods, "one", cause),
		"internal":  apierrors.NewInternalError(cause),
	}
	for name, err := range terminal {
		if isTransientError(err) {
			t.Errorf("%s error is transient: %v", name, err)
		}
	}
}

// validationError returns what Reconcile reports for a spec that validateSpec rejects.
func validationError(t *testing.T, spec koolnav1alpha1.KoolnaSpec) error {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := errors.Join(clientgoscheme.AddToScheme(scheme), koolnav1alpha1.AddToScheme(scheme)); err != nil {
		t.Fatalf("build scheme: %v", err)
	}
	koolna := &koolnav1alpha1.Koolna{
		ObjectMeta: metav1.ObjectMeta{Name: "invalid", Namespace: "default"},
		Spec:       spec,
	}
	r := &KoolnaReconciler{
		Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(koolna).WithStatusSubresource(koolna).Build(),
		Scheme: scheme,
	}
	_, err := r.Reconcile(context.Background(), reconcile.Request{
		NamespacedName: types.NamespacedName{Name: "invalid", Namespace: "default"},
	})
	return err
}

func TestIsTransientError_RejectsSpecValidationErrors(t *testing.T) {
	valid := koolnav1alpha1.KoolnaSpec{
		Repo: "https://github.com/owner/repo", Branch: "main",
		Image: "ghcr.io/buvis/koolna-base:v1", Storage: resource.MustParse("1Gi"),
	}
	badBranch, badRepo := valid, valid
	badBranch.Branch = "main; rm -rf /"
	badRepo.Repo = "invalid repo$(evil)"
	for want, spec := range map[string]koolnav1alpha1.KoolnaSpec{"invalid branch": badBranch, "invalid repo": badRepo} {
		err := validationError(t, spec)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected a %q validation error, got %v", want, err)
		}
		if isTransientError(err) {
			t.Errorf("validation error is transient: %v", err)
		}
	}
}
