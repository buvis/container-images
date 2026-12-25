package controller

import (
	"regexp"
	"testing"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

type hashInputChange struct {
	name   string
	change func(*koolnav1alpha1.Koolna, *podImages)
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
func hashFixture() (*koolnav1alpha1.Koolna, podImages) {
	uid := int64(1000)
	koolna := &koolnav1alpha1.Koolna{Spec: koolnav1alpha1.KoolnaSpec{
		Image: "ghcr.io/buvis/koolna-base:v1", Repo: "https://github.com/buvis/one", Branch: "master",
		GitSecretRef: "git-creds", EnvSecretRef: "env-vars",
		DotfilesRepo: "https://github.com/buvis/dotfiles", DotfilesMethod: "bare-git",
		DotfilesBareDir: ".buvis", DotfilesCommand: "make install", InitCommand: "make init",
		Shell: "/bin/bash", SSHPublicKey: "ssh-ed25519 AAAA one", RunAsUser: &uid,
		Resources: koolnav1alpha1.KoolnaResources{
			Koolna:         hashFixtureResources("1", "1Gi"),
			SessionManager: hashFixtureResources("100m", "128Mi"),
		},
	}}
	return koolna, podImages{GitClone: validGitCloneEnv, SessionManager: validSessionManagerEnv}
}

func hashInputChanges() []hashInputChange {
	type K = koolnav1alpha1.Koolna
	return []hashInputChange{
		{"image", func(k *K, _ *podImages) { k.Spec.Image += "0" }},
		{"git-clone image", func(_ *K, i *podImages) { i.GitClone += "0" }},
		{"session-manager image", func(_ *K, i *podImages) { i.SessionManager += "0" }},
		{"repo", func(k *K, _ *podImages) { k.Spec.Repo += "-two" }},
		{"branch", func(k *K, _ *podImages) { k.Spec.Branch += "-two" }},
		{"git secret ref", func(k *K, _ *podImages) { k.Spec.GitSecretRef += "-two" }},
		{"env secret ref", func(k *K, _ *podImages) { k.Spec.EnvSecretRef = "" }},
		{"dotfiles repo", func(k *K, _ *podImages) { k.Spec.DotfilesRepo += "-two" }},
		{"dotfiles method", func(k *K, _ *podImages) { k.Spec.DotfilesMethod = "command" }},
		{"dotfiles bare dir", func(k *K, _ *podImages) { k.Spec.DotfilesBareDir += "-two" }},
		{"dotfiles command", func(k *K, _ *podImages) { k.Spec.DotfilesCommand += " all" }},
		{"init command", func(k *K, _ *podImages) { k.Spec.InitCommand += " all" }},
		{"shell", func(k *K, _ *podImages) { k.Spec.Shell = "/bin/zsh" }},
		{"ssh public key", func(k *K, _ *podImages) { k.Spec.SSHPublicKey = "ssh-ed25519 AAAA two" }},
		{"run-as user", func(k *K, _ *podImages) { *k.Spec.RunAsUser = 1001 }},
		{"koolna resource limit", func(k *K, _ *podImages) {
			k.Spec.Resources.Koolna.Limits[corev1.ResourceMemory] = resource.MustParse("2Gi")
		}},
		{"session-manager resource request", func(k *K, _ *podImages) {
			k.Spec.Resources.SessionManager.Requests[corev1.ResourceMemory] = resource.MustParse("256Mi")
		}},
	}
}

func TestPodInputHash_ChangesWithEachInput(t *testing.T) {
	koolna, images := hashFixture()
	base := podInputHash(koolna, images)
	if !sha256Hex.MatchString(base) {
		t.Fatalf("hash %q is not lowercase hex SHA-256", base)
	}
	for range 20 {
		again, againImages := hashFixture()
		if got := podInputHash(again, againImages); got != base {
			t.Fatalf("hash of equal inputs is unstable: %q then %q", base, got)
		}
	}
	seen := map[string]string{base: "unchanged"}
	for _, tc := range hashInputChanges() {
		t.Run(tc.name, func(t *testing.T) {
			changed, changedImages := hashFixture()
			tc.change(changed, &changedImages)
			got := podInputHash(changed, changedImages)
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
		{"repo/branch boundary", func(k *K, _ *podImages) {
			k.Spec.Repo, k.Spec.Branch = k.Spec.Repo+"m", "aster"
		}},
		{"swapped secret refs", func(k *K, _ *podImages) {
			k.Spec.GitSecretRef, k.Spec.EnvSecretRef = k.Spec.EnvSecretRef, k.Spec.GitSecretRef
		}},
		{"swapped sidecar images", func(_ *K, i *podImages) {
			i.GitClone, i.SessionManager = i.SessionManager, i.GitClone
		}},
		{"swapped container resources", func(k *K, _ *podImages) {
			r := &k.Spec.Resources
			r.Koolna, r.SessionManager = r.SessionManager, r.Koolna
		}},
		{"unset run-as user is not defaulted to 1000", func(k *K, _ *podImages) {
			k.Spec.RunAsUser = nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			koolna, images := hashFixture()
			base := podInputHash(koolna, images)
			tc.change(koolna, &images)
			if got := podInputHash(koolna, images); got == base {
				t.Errorf("%s did not change the hash", tc.name)
			}
		})
	}
}

func TestPodInputHash_HashesAnEmptySpec(t *testing.T) {
	empty := podInputHash(&koolnav1alpha1.Koolna{}, podImages{})
	if !sha256Hex.MatchString(empty) {
		t.Fatalf("hash %q is not lowercase hex SHA-256", empty)
	}
	koolna, images := hashFixture()
	if empty == podInputHash(koolna, images) {
		t.Error("empty and populated inputs share a hash")
	}
}

func TestPodInputHash_IgnoresExcludedFields(t *testing.T) {
	type K = koolnav1alpha1.Koolna
	size := resource.MustParse("20Gi")
	cases := []hashInputChange{
		{"spec.storage", func(k *K, _ *podImages) { k.Spec.Storage = size }},
		{"spec.cacheSize", func(k *K, _ *podImages) { k.Spec.CacheSize = &size }},
		{"spec.cacheStorageClass", func(k *K, _ *podImages) { k.Spec.CacheStorageClass = ptrString("fast") }},
		{"spec.suspended", func(k *K, _ *podImages) { k.Spec.Suspended = true }},
		{"spec.deletionPolicy", func(k *K, _ *podImages) {
			k.Spec.DeletionPolicy = koolnav1alpha1.DeletionPolicyRetain
		}},
		// The caller passes resolved images, so the raw override is not an input.
		{"spec.images", func(k *K, _ *podImages) {
			k.Spec.Images = &koolnav1alpha1.KoolnaImages{GitClone: ptrString("other")}
		}},
		{"status", func(k *K, _ *podImages) { k.Status.Phase = koolnav1alpha1.KoolnaPhaseRunning }},
		{"metadata", func(k *K, _ *podImages) {
			k.Name, k.Generation = "other", 7
			k.Annotations = map[string]string{"a": "b"}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			koolna, images := hashFixture()
			base := podInputHash(koolna, images)
			tc.change(koolna, &images)
			if got := podInputHash(koolna, images); got != base {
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
