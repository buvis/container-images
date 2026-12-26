// Package podspec builds the pod that runs a Koolna workspace.
package podspec

import (
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
	"github.com/buvis/koolna-operator/internal/markers"
)

const (
	SharedSecretName      = "koolna-credentials"
	envDefaultsSecretName = "koolna-env-defaults"
)

const WorkspaceVolumeName = "workspace"
const CacheVolumeName = "cache"
const SSHPubkeyVolumeName = "ssh-pubkey"

// DotfilesMethod* mirrors the bounded set of values KoolnaSpec.DotfilesMethod
// accepts. Kept as package constants so validation, envvar wiring, and error
// messages cannot drift.
const (
	DotfilesMethodNone    = "none"
	DotfilesMethodBareGit = "bare-git"
	DotfilesMethodClone   = "clone"
	DotfilesMethodCommand = "command"
)

type DotfilesConfig struct {
	Repo    string
	Method  string
	BareDir string
	Command string
}

func DotfilesConfigFromSpec(spec koolnav1alpha1.KoolnaSpec) DotfilesConfig {
	repo := spec.DotfilesRepo
	if repo != "" {
		repo = ResolveRepoURL(repo)
	}
	return DotfilesConfig{
		Repo:    repo,
		Method:  spec.DotfilesMethod,
		BareDir: spec.DotfilesBareDir,
		Command: spec.DotfilesCommand,
	}
}

func ResolveRepoURL(raw string) string {
	if strings.HasPrefix(raw, "https://") {
		return raw
	}
	return "https://github.com/" + raw
}

// resolveRunAsUser returns the UID the koolna container should run as.
// Defaults to 1000, which matches the buvis/koolna-* base images.
func resolveRunAsUser(koolna *koolnav1alpha1.Koolna) int64 {
	if koolna.Spec.RunAsUser != nil {
		return *koolna.Spec.RunAsUser
	}
	return 1000
}

func BuildGitCloneInitContainer(koolna *koolnav1alpha1.Koolna, image string) corev1.Container {
	repoURL := ResolveRepoURL(koolna.Spec.Repo)
	uid := resolveRunAsUser(koolna)
	uidStr := strconv.FormatInt(uid, 10)

	env := []corev1.EnvVar{
		{Name: "REPO_URL", Value: repoURL},
		{Name: "REPO_BRANCH", Value: koolna.Spec.Branch},
		{Name: "KOOLNA_UID", Value: uidStr},
		{Name: "KOOLNA_GID", Value: uidStr},
	}
	env = append(env, buildGitCredentialEnvVars(koolna.Spec.GitSecretRef)...)

	return corev1.Container{
		Name:  "git-clone",
		Image: image,
		Env:   env,
		VolumeMounts: []corev1.VolumeMount{
			{
				Name:      WorkspaceVolumeName,
				MountPath: "/workspace",
				SubPath:   "workspace",
			},
			{
				Name:      CacheVolumeName,
				MountPath: "/cache",
			},
		},
	}
}

func BuildDotfilesEnvVars(cfg DotfilesConfig) []corev1.EnvVar {
	if cfg.Method == DotfilesMethodNone {
		return nil
	}
	if cfg.Repo == "" && cfg.Command == "" {
		return nil
	}

	method := cfg.Method
	if method == "" {
		if cfg.Command != "" {
			method = DotfilesMethodCommand
		} else {
			method = DotfilesMethodClone
		}
	}

	env := []corev1.EnvVar{
		{Name: "DOTFILES_METHOD", Value: method},
	}

	if (method == DotfilesMethodBareGit || method == DotfilesMethodClone) && cfg.Repo != "" {
		env = append(env, corev1.EnvVar{Name: "DOTFILES_REPO", Value: cfg.Repo})
	}

	if method == DotfilesMethodBareGit && cfg.BareDir != "" {
		env = append(env, corev1.EnvVar{Name: "DOTFILES_BARE_DIR", Value: cfg.BareDir})
	}

	if cfg.Command != "" {
		env = append(env, corev1.EnvVar{Name: "DOTFILES_COMMAND", Value: cfg.Command})
	}

	return env
}

func buildGitCredentialEnvVars(gitSecretRef string) []corev1.EnvVar {
	if gitSecretRef == "" {
		return nil
	}
	return []corev1.EnvVar{
		{
			Name: "GIT_USERNAME",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: gitSecretRef},
					Key:                  "username",
					Optional:             boolPtr(true),
				},
			},
		},
		{
			Name: "GIT_TOKEN",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: gitSecretRef},
					Key:                  "token",
					Optional:             boolPtr(true),
				},
			},
		},
		{
			Name: "GIT_NAME",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: gitSecretRef},
					Key:                  "name",
					Optional:             boolPtr(true),
				},
			},
		},
		{
			Name: "GIT_EMAIL",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: gitSecretRef},
					Key:                  "email",
					Optional:             boolPtr(true),
				},
			},
		},
	}
}

// PodImages bundles the resolved image references passed into BuildPodSpec.
// Using a typed struct prevents callers from accidentally swapping the two
// adjacent string parameters at the call site.
type PodImages struct {
	GitClone       string
	SessionManager string
}

func BuildPodSpec(koolna *koolnav1alpha1.Koolna, pvcName, cachePVCName string, dotfiles DotfilesConfig, images PodImages) *corev1.Pod {
	shareProcessNamespace := true

	shell := koolna.Spec.Shell
	if shell == "" {
		shell = "/bin/bash"
	}

	repoURL := ResolveRepoURL(koolna.Spec.Repo)

	sidecarEnv := []corev1.EnvVar{
		{Name: "KOOLNA_AUTH_SECRET", Value: AuthSecretName(koolna)},
		{Name: "KOOLNA_SHARED_SECRET", Value: SharedSecretName},
		{Name: "KOOLNA_NAMESPACE", Value: koolna.Namespace},
		{Name: "KOOLNA_SHELL", Value: shell},
		{Name: "KOOLNA_CREDENTIAL_PATHS", Value: ".claude/.credentials.json,.claude.json,.codex"},
		{Name: "REPO_URL", Value: repoURL},
	}
	sidecarEnv = append(sidecarEnv, buildGitCredentialEnvVars(koolna.Spec.GitSecretRef)...)

	// Dotfiles install + INIT_COMMAND now run as PID 1 of the koolna container
	// (via /cache/.koolna/bootstrap.sh) so memory is billed to koolna's cgroup
	// instead of the sidecar's smaller limit.
	koolnaEnv := []corev1.EnvVar{
		{Name: "GIT_CONFIG_GLOBAL", Value: markers.GitConfig},
		{Name: "MISE_TRUSTED_CONFIG_PATHS", Value: "/workspace"},
	}
	koolnaEnv = append(koolnaEnv, BuildDotfilesEnvVars(dotfiles)...)
	if koolna.Spec.InitCommand != "" {
		koolnaEnv = append(koolnaEnv, corev1.EnvVar{Name: "INIT_COMMAND", Value: koolna.Spec.InitCommand})
	}

	// Cluster-wide env defaults first, then per-workspace overrides.
	// K8s applies envFrom sources in order; later values shadow earlier ones.
	envFrom := []corev1.EnvFromSource{
		{
			SecretRef: &corev1.SecretEnvSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: envDefaultsSecretName},
				Optional:             boolPtr(true),
			},
		},
	}
	if koolna.Spec.EnvSecretRef != "" {
		envFrom = append(envFrom, corev1.EnvFromSource{
			SecretRef: &corev1.SecretEnvSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: koolna.Spec.EnvSecretRef},
				Optional:             boolPtr(true),
			},
		})
	}

	wsMount := corev1.VolumeMount{Name: WorkspaceVolumeName, MountPath: "/workspace", SubPath: "workspace"}
	cacheMount := corev1.VolumeMount{Name: CacheVolumeName, MountPath: "/cache"}

	koolnaUID := resolveRunAsUser(koolna)

	sidecarMounts := []corev1.VolumeMount{wsMount, cacheMount}
	volumes := []corev1.Volume{
		buildWorkspaceVolume(pvcName),
		buildCacheVolume(cachePVCName),
	}
	if koolna.Spec.SSHPublicKey != "" {
		mode := int32(0644)
		volumes = append(volumes, corev1.Volume{
			Name: SSHPubkeyVolumeName,
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{Name: SSHConfigMapName(koolna)},
					DefaultMode:          &mode,
					// Optional so an existing pod does not crash-loop on restart if
					// the user clears sshPublicKey (which deletes the ConfigMap).
					// Entrypoint `setup_sshd` already no-ops when the file is absent.
					Optional: boolPtr(true),
				},
			},
		})
		sidecarMounts = append(sidecarMounts, corev1.VolumeMount{
			Name:      SSHPubkeyVolumeName,
			MountPath: "/etc/koolna/ssh",
			ReadOnly:  true,
		})
	}

	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      koolna.Name,
			Namespace: koolna.Namespace,
			Labels: map[string]string{
				"koolna.buvis.net/name": koolna.Name,
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy:         corev1.RestartPolicyAlways,
			ServiceAccountName:    "koolna-auth-syncer",
			ShareProcessNamespace: &shareProcessNamespace,
			InitContainers: []corev1.Container{
				BuildGitCloneInitContainer(koolna, images.GitClone),
			},
			Containers: []corev1.Container{
				{
					Name:       "koolna",
					Image:      koolna.Spec.Image,
					Command:    []string{"sh", "-c", "exec " + markers.BootstrapScript},
					WorkingDir: "/workspace",
					Resources:  resolveContainerResources(koolnaDefaultResources, koolna.Spec.Resources.Koolna),
					EnvFrom:    envFrom,
					Env:        koolnaEnv,
					SecurityContext: &corev1.SecurityContext{
						RunAsUser:  &koolnaUID,
						RunAsGroup: &koolnaUID,
					},
					VolumeMounts: []corev1.VolumeMount{wsMount, cacheMount},
				},
				{
					Name:      "session-manager",
					Image:     images.SessionManager,
					Command:   []string{"/entrypoint.sh"},
					Resources: resolveContainerResources(sessionManagerDefaultResources, koolna.Spec.Resources.SessionManager),
					EnvFrom:   envFrom,
					Env:       sidecarEnv,
					Ports: []corev1.ContainerPort{
						{ContainerPort: 2222, Protocol: corev1.ProtocolTCP},
					},
					// Startup and readiness check the sentinel file that the
					// entrypoint writes once the tmux session exists (a container
					// restart clears it). Liveness checks that the recorded PID is
					// still the main container. An absent PID record passes,
					// because an older sidecar image never writes it.
					StartupProbe: &corev1.Probe{
						ProbeHandler: corev1.ProbeHandler{
							Exec: &corev1.ExecAction{
								Command: []string{"test", "-f", "/tmp/koolna-ready"},
							},
						},
						InitialDelaySeconds: 60,
						PeriodSeconds:       10,
						FailureThreshold:    240,
					},
					ReadinessProbe: &corev1.Probe{
						ProbeHandler: corev1.ProbeHandler{
							Exec: &corev1.ExecAction{
								Command: []string{"test", "-f", "/tmp/koolna-ready"},
							},
						},
						PeriodSeconds:    30,
						FailureThreshold: 3,
					},
					LivenessProbe: &corev1.Probe{
						ProbeHandler: corev1.ProbeHandler{
							Exec: &corev1.ExecAction{
								Command: []string{"sh", "-c", `p=$(cat /tmp/koolna-target-pid 2>/dev/null) || exit 0; [ -d "/proc/$p" ] && [ "$p" = "$(cat ` + markers.PidFile + `)" ]`},
							},
						},
						InitialDelaySeconds: 60,
						PeriodSeconds:       10,
						FailureThreshold:    3,
						TimeoutSeconds:      5,
					},
					SecurityContext: &corev1.SecurityContext{
						Capabilities: &corev1.Capabilities{
							Add: []corev1.Capability{"SYS_PTRACE", "SYS_ADMIN"},
						},
					},
					VolumeMounts: sidecarMounts,
				},
			},
			Volumes: volumes,
		},
	}
}

func buildWorkspaceVolume(pvcName string) corev1.Volume {
	return corev1.Volume{
		Name: WorkspaceVolumeName,
		VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
				ClaimName: pvcName,
			},
		},
	}
}

func buildCacheVolume(cachePVCName string) corev1.Volume {
	return corev1.Volume{
		Name: CacheVolumeName,
		VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
				ClaimName: cachePVCName,
			},
		},
	}
}

func boolPtr(b bool) *bool { return &b }

// Default per-container resource requirements. Sized for a dev pod that may
// compile Rust/Node code: the 14-min first-start install storm fits under the
// session-manager cap (observed peak 270m/309Mi), and the koolna limits leave
// room for compiles on a 7-core / 14Gi node.
var (
	koolnaDefaultResources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("250m"),
			corev1.ResourceMemory: resource.MustParse("512Mi"),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("6"),
			corev1.ResourceMemory: resource.MustParse("8Gi"),
		},
	}

	sessionManagerDefaultResources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("50m"),
			corev1.ResourceMemory: resource.MustParse("128Mi"),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("500m"),
			corev1.ResourceMemory: resource.MustParse("512Mi"),
		},
	}
)

// resolveContainerResources merges a per-container override onto defaults by
// key: any request or limit set in override replaces only that entry. Missing
// override keys fall back to the default value.
func resolveContainerResources(defaults corev1.ResourceRequirements, override *corev1.ResourceRequirements) corev1.ResourceRequirements {
	out := corev1.ResourceRequirements{
		Requests: corev1.ResourceList{},
		Limits:   corev1.ResourceList{},
	}
	for k, v := range defaults.Requests {
		out.Requests[k] = v
	}
	for k, v := range defaults.Limits {
		out.Limits[k] = v
	}
	if override == nil {
		return out
	}
	for k, v := range override.Requests {
		out.Requests[k] = v
	}
	for k, v := range override.Limits {
		out.Limits[k] = v
	}
	return out
}

func AuthSecretName(koolna *koolnav1alpha1.Koolna) string {
	return koolna.Name + "-auth"
}

func SSHConfigMapName(koolna *koolnav1alpha1.Koolna) string {
	return koolna.Name + "-ssh"
}
