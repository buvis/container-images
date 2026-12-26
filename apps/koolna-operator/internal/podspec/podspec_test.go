package podspec

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
	"github.com/buvis/koolna-operator/internal/markers"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// testGitCloneImage and testSessionManagerImage are placeholder pinned
// references used by BuildPodSpec/BuildGitCloneInitContainer in tests. The
// real defaults flow from the koolna-images ConfigMap at runtime. Digests
// are padded to 64 hex chars so they match the CRD pattern and the runtime
// validator's expected format.
const testGitCloneImage = "ghcr.io/buvis/koolna-git-clone:test@sha256:dead000000000000000000000000000000000000000000000000000000000000"
const testSessionManagerImage = "ghcr.io/buvis/koolna-session-manager:test@sha256:beef000000000000000000000000000000000000000000000000000000000000"

// Test fixture string constants. Names mirror the literal values used by the
// production BuildPodSpec/BuildGitCloneInitContainer code paths; centralising
// them here keeps assertions and fixtures in lockstep.
const (
	koolnaContainerName         = "koolna"
	sessionManagerContainerName = "session-manager"
	workspaceMountPath          = "/workspace"
	testEnvSecretRef            = "my-env"
)

func minimalKoolna() *koolnav1alpha1.Koolna {
	return &koolnav1alpha1.Koolna{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test",
			Namespace: "koolna",
		},
		Spec: koolnav1alpha1.KoolnaSpec{
			Repo:   "https://github.com/example/repo",
			Branch: "main",
			Image:  "ghcr.io/buvis/koolna:latest",
		},
	}
}

func TestBuildPodSpec_WorkspaceMount(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	var wsFound, cacheFound bool
	for _, c := range pod.Spec.Containers {
		if c.Name != koolnaContainerName {
			continue
		}
		for _, vm := range c.VolumeMounts {
			if vm.MountPath == workspaceMountPath && vm.SubPath == WorkspaceVolumeName {
				wsFound = true
			}
			if vm.MountPath == "/cache" {
				cacheFound = true
			}
		}
	}

	if !wsFound {
		t.Error("main container: expected VolumeMount at /workspace with SubPath=workspace")
	}
	if !cacheFound {
		t.Error("main container: expected VolumeMount at /cache")
	}
}

func TestBuildPodSpec_WorkingDir(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	for _, c := range pod.Spec.Containers {
		if c.Name == koolnaContainerName {
			if c.WorkingDir != workspaceMountPath {
				t.Errorf("main container WorkingDir: got %q, want /workspace", c.WorkingDir)
			}
			return
		}
	}
	t.Error("koolna container not found")
}

func TestBuildPodSpec_GitConfigGlobal(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	for _, c := range pod.Spec.Containers {
		if c.Name != koolnaContainerName {
			continue
		}
		for _, e := range c.Env {
			if e.Name == "GIT_CONFIG_GLOBAL" {
				if e.Value != markers.GitConfig {
					t.Errorf("GIT_CONFIG_GLOBAL: got %q, want %q", e.Value, markers.GitConfig)
				}
				return
			}
		}
		t.Error("main container: GIT_CONFIG_GLOBAL env var not found")
		return
	}
	t.Error("koolna container not found")
}

func TestBuildPodSpec_MiseTrustedConfigPath(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	// Cache dirs (XDG_CACHE_HOME, MISE_CACHE_DIR, UV_CACHE_DIR) must NOT be
	// pinned to /cache. Pinning them to the cache PVC puts the cache on a
	// different filesystem from the install target ($HOME/.local/share/mise on
	// overlay), which defeats hardlinks and produces "Failed to hardlink files"
	// warnings on every install.
	disallowed := map[string]struct{}{
		"XDG_CACHE_HOME": {},
		"MISE_CACHE_DIR": {},
		"UV_CACHE_DIR":   {},
	}

	for _, c := range pod.Spec.Containers {
		if c.Name != koolnaContainerName {
			continue
		}
		var miseTrusted string
		for _, e := range c.Env {
			if _, bad := disallowed[e.Name]; bad {
				t.Errorf("main container env %s must not be set (pinning caches to /cache breaks hardlinks)", e.Name)
			}
			if e.Name == "MISE_TRUSTED_CONFIG_PATHS" {
				miseTrusted = e.Value
			}
		}
		if miseTrusted != workspaceMountPath {
			t.Errorf("main container env MISE_TRUSTED_CONFIG_PATHS: got %q, want /workspace", miseTrusted)
		}
		return
	}
	t.Error("koolna container not found")
}

func TestBuildPodSpec_KoolnaRunsAsRequestedUser(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	for _, c := range pod.Spec.Containers {
		if c.Name != koolnaContainerName {
			continue
		}
		if c.SecurityContext == nil {
			t.Fatal("main container SecurityContext should be set so bootstrap.sh runs as the target user")
		}
		if c.SecurityContext.RunAsUser == nil || *c.SecurityContext.RunAsUser != 1000 {
			t.Errorf("main container RunAsUser: got %v, want 1000", c.SecurityContext.RunAsUser)
		}
		if c.SecurityContext.RunAsGroup == nil || *c.SecurityContext.RunAsGroup != 1000 {
			t.Errorf("main container RunAsGroup: got %v, want 1000", c.SecurityContext.RunAsGroup)
		}
		return
	}
	t.Error("koolna container not found")
}

func TestBuildPodSpec_KoolnaRunAsUserHonorsSpec(t *testing.T) {
	koolna := minimalKoolna()
	custom := int64(2000)
	koolna.Spec.RunAsUser = &custom
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	for _, c := range pod.Spec.Containers {
		if c.Name != koolnaContainerName {
			continue
		}
		if c.SecurityContext == nil || c.SecurityContext.RunAsUser == nil || *c.SecurityContext.RunAsUser != 2000 {
			t.Errorf("main container RunAsUser: got %v, want 2000", c.SecurityContext)
		}
		return
	}
	t.Error("koolna container not found")
}

func TestBuildPodSpec_SidecarNoUserEnvVars(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	forbidden := []string{"KOOLNA_HOME", "KOOLNA_UID", "KOOLNA_USERNAME"}

	for _, c := range pod.Spec.Containers {
		if c.Name != sessionManagerContainerName {
			continue
		}
		for _, e := range c.Env {
			for _, name := range forbidden {
				if e.Name == name {
					t.Errorf("session-manager should not have env var %s", name)
				}
			}
		}
		return
	}
	t.Error("session-manager container not found")
}

func TestBuildPodSpec_SidecarStartupProbeAllowsSlowDotfiles(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	for _, c := range pod.Spec.Containers {
		if c.Name != sessionManagerContainerName {
			continue
		}
		if c.StartupProbe == nil {
			t.Fatal("session-manager: expected StartupProbe to be set so dotfiles install does not trip readiness")
		}
		if c.StartupProbe.Exec == nil || len(c.StartupProbe.Exec.Command) < 3 ||
			c.StartupProbe.Exec.Command[0] != "test" ||
			c.StartupProbe.Exec.Command[1] != "-f" ||
			c.StartupProbe.Exec.Command[2] != "/tmp/koolna-ready" {
			t.Errorf("session-manager StartupProbe should be `test -f /tmp/koolna-ready`, got %v", c.StartupProbe.Exec)
		}
		// Budget must comfortably exceed observed cold-start (~30 min) so the
		// startup probe stays running while dotfiles install completes.
		budget := int64(c.StartupProbe.PeriodSeconds) * int64(c.StartupProbe.FailureThreshold)
		if budget < 1800 {
			t.Errorf("session-manager StartupProbe budget %ds is too tight for dotfiles install", budget)
		}
		// Initial delay silences the kubelet's "Unhealthy: Startup probe
		// failed" warnings during the first minute of pod startup. The
		// Bootstrapped condition surfaces real failures within seconds,
		// so the kubelet never needs to learn about them via probe noise.
		if c.StartupProbe.InitialDelaySeconds != 60 {
			t.Errorf("session-manager StartupProbe should delay initial probing to 60s so kubelet stops logging Unhealthy events during the first minute of bootstrap, got %d", c.StartupProbe.InitialDelaySeconds)
		}
		if c.ReadinessProbe == nil {
			t.Fatal("session-manager: expected ReadinessProbe to be set")
		}
		if c.ReadinessProbe.PeriodSeconds < 10 {
			t.Errorf("session-manager ReadinessProbe PeriodSeconds=%d is too noisy", c.ReadinessProbe.PeriodSeconds)
		}
		if c.ReadinessProbe.Exec == nil || len(c.ReadinessProbe.Exec.Command) < 3 ||
			c.ReadinessProbe.Exec.Command[0] != "test" ||
			c.ReadinessProbe.Exec.Command[1] != "-f" ||
			c.ReadinessProbe.Exec.Command[2] != "/tmp/koolna-ready" {
			t.Errorf("session-manager ReadinessProbe should be `test -f /tmp/koolna-ready`, got %v", c.ReadinessProbe.Exec.Command)
		}
		return
	}
	t.Error("session-manager container not found")
}

func TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID(t *testing.T) {
	pod := BuildPodSpec(minimalKoolna(), "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})
	c := containerByName(pod, sessionManagerContainerName)
	if c == nil {
		t.Fatal("session-manager container not found")
	}
	probe := c.LivenessProbe
	if probe == nil || probe.Exec == nil {
		t.Fatalf("session-manager: expected an exec LivenessProbe, got %v", probe)
	}
	got := [4]int32{probe.InitialDelaySeconds, probe.PeriodSeconds, probe.FailureThreshold, probe.TimeoutSeconds}
	if want := [4]int32{60, 10, 3, 5}; got != want {
		t.Errorf("LivenessProbe delay, period, failure threshold, timeout: got %v, want %v", got, want)
	}
	script := `p=$(cat /tmp/koolna-target-pid 2>/dev/null) || exit 0; [ -d "/proc/$p" ] && [ "$p" = "$(cat /cache/.koolna/pid)" ]`
	command := probe.Exec.Command
	if want := []string{"sh", "-c", script}; !slices.Equal(command, want) {
		t.Fatalf("LivenessProbe command: got %q, want %q", command, want)
	}
	assertLivenessScriptExits(t, command[2])
}

// assertLivenessScriptExits runs the probe script against fake PID files and a
// fake proc dir. An empty target or marker means that the file is absent.
func assertLivenessScriptExits(t *testing.T, script string) {
	t.Helper()
	cases := []struct {
		name, target, marker string
		live                 []string
		healthy              bool
	}{
		{name: "absent target file from an older sidecar", marker: "7", live: []string{"7"}, healthy: true},
		{name: "live recorded PID", target: "7\n", marker: "7\n", live: []string{"1", "7"}, healthy: true},
		{name: "other live recorded PID", target: "4242\n", marker: "4242\n", live: []string{"4242", "9"}, healthy: true},
		{name: "PID without a proc directory", target: "7\n", marker: "7\n", live: []string{"1", "77"}},
		{name: "live PID that differs from the marker", target: "12\n", marker: "123\n", live: []string{"12", "123"}},
		{name: "empty target file", target: "\n", marker: "7\n", live: []string{"7"}},
		{name: "absent marker file", target: "7\n", live: []string{"7"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := runLivenessScript(t, script, tc.target, tc.marker, tc.live)
			if tc.healthy {
				if err != nil {
					t.Errorf("expected exit 0, got %v", err)
				}
				return
			}
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) {
				t.Errorf("expected a non-zero exit, got %v", err)
			}
		})
	}
}

// runLivenessScript moves the three paths of script below a temp dir, lays out
// the fixtures there and returns the result of `sh -c`.
func runLivenessScript(t *testing.T, script, target, marker string, live []string) error {
	t.Helper()
	root := t.TempDir()
	targetFile := filepath.Join(root, "target-pid")
	markerFile := filepath.Join(root, "marker-pid")
	procDir := filepath.Join(root, "proc")

	moves := []string{"/tmp/koolna-target-pid", targetFile, "/proc", procDir, markers.PidFile, markerFile}
	for i := 0; i < len(moves); i += 2 {
		if !strings.Contains(script, moves[i]) {
			t.Fatalf("script %q lacks the path %q", script, moves[i])
		}
	}
	for _, pid := range live {
		if err := os.MkdirAll(filepath.Join(procDir, pid), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string]string{targetFile: target, markerFile: marker} {
		if content == "" {
			continue
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return exec.Command("sh", "-c", strings.NewReplacer(moves...).Replace(script)).Run()
}

func TestBuildGitCloneInitContainer_WorkspaceMount(t *testing.T) {
	koolna := minimalKoolna()
	c := BuildGitCloneInitContainer(koolna, testGitCloneImage)

	var found bool
	for _, vm := range c.VolumeMounts {
		if vm.MountPath == workspaceMountPath && vm.SubPath == WorkspaceVolumeName {
			found = true
		}
	}
	if !found {
		t.Error("init container: expected VolumeMount at /workspace with SubPath=workspace")
	}
}

func TestBuildGitCloneInitContainer_UsesKoolnaGitCloneImage(t *testing.T) {
	koolna := minimalKoolna()
	c := BuildGitCloneInitContainer(koolna, testGitCloneImage)

	if !strings.HasPrefix(c.Image, "ghcr.io/buvis/koolna-git-clone") {
		t.Errorf("init container image: got %q, want prefix ghcr.io/buvis/koolna-git-clone", c.Image)
	}
	if len(c.Command) != 0 || len(c.Args) != 0 {
		t.Error("init container should rely on the image ENTRYPOINT, not an inline script")
	}
}

func TestBuildGitCloneInitContainer_RepoEnv(t *testing.T) {
	koolna := minimalKoolna()
	c := BuildGitCloneInitContainer(koolna, testGitCloneImage)

	envByName := make(map[string]string, len(c.Env))
	for _, e := range c.Env {
		envByName[e.Name] = e.Value
	}
	if envByName["REPO_URL"] == "" {
		t.Error("init container: REPO_URL env var missing")
	}
	if _, ok := envByName["REPO_BRANCH"]; !ok {
		t.Error("init container: REPO_BRANCH env var missing")
	}
}

func TestBuildGitCloneInitContainer_WithGitSecret(t *testing.T) {
	koolna := minimalKoolna()
	koolna.Spec.GitSecretRef = "my-git-secret"
	c := BuildGitCloneInitContainer(koolna, testGitCloneImage)

	wanted := map[string]bool{"GIT_USERNAME": false, "GIT_TOKEN": false, "GIT_NAME": false, "GIT_EMAIL": false}
	for _, e := range c.Env {
		if _, ok := wanted[e.Name]; ok {
			wanted[e.Name] = true
		}
	}
	for name, seen := range wanted {
		if !seen {
			t.Errorf("init container with git secret: missing %s env var", name)
		}
	}
}

func TestBuildGitCloneInitContainer_WithoutGitSecret(t *testing.T) {
	koolna := minimalKoolna()
	koolna.Spec.GitSecretRef = ""
	c := BuildGitCloneInitContainer(koolna, testGitCloneImage)

	for _, e := range c.Env {
		switch e.Name {
		case "GIT_USERNAME", "GIT_TOKEN", "GIT_NAME", "GIT_EMAIL":
			t.Errorf("init container without git secret should not set %s", e.Name)
		}
	}
}

func TestBuildPodSpec_CacheVolumeIsPVC(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	for _, v := range pod.Spec.Volumes {
		if v.Name != CacheVolumeName {
			continue
		}
		if v.PersistentVolumeClaim == nil {
			t.Error("cache volume should use PersistentVolumeClaim source, not EmptyDir")
		}
		return
	}
	t.Error("cache volume not found in pod spec")
}

func TestBuildPodSpec_CacheVolumeMount(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	containers := []string{koolnaContainerName, sessionManagerContainerName}
	for _, name := range containers {
		var found bool
		for _, c := range pod.Spec.Containers {
			if c.Name != name {
				continue
			}
			for _, vm := range c.VolumeMounts {
				if vm.Name == CacheVolumeName && vm.MountPath == "/cache" {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("container %q: expected VolumeMount for cache volume at /cache", name)
		}
	}
}

func containerByName(pod *corev1.Pod, name string) *corev1.Container {
	for i := range pod.Spec.Containers {
		if pod.Spec.Containers[i].Name == name {
			return &pod.Spec.Containers[i]
		}
	}
	return nil
}

func TestBuildPodSpec_DefaultResources_Koolna(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	c := containerByName(pod, koolnaContainerName)
	if c == nil {
		t.Fatal("koolna container not found")
	}
	if got, want := c.Resources.Requests.Cpu().String(), "250m"; got != want {
		t.Errorf("koolna requests.cpu: got %q, want %q", got, want)
	}
	if got, want := c.Resources.Requests.Memory().String(), "512Mi"; got != want {
		t.Errorf("koolna requests.memory: got %q, want %q", got, want)
	}
	if got, want := c.Resources.Limits.Cpu().String(), "6"; got != want {
		t.Errorf("koolna limits.cpu: got %q, want %q", got, want)
	}
	if got, want := c.Resources.Limits.Memory().String(), "8Gi"; got != want {
		t.Errorf("koolna limits.memory: got %q, want %q", got, want)
	}
}

func TestBuildPodSpec_DefaultResources_SessionManager(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	c := containerByName(pod, "session-manager")
	if c == nil {
		t.Fatal("session-manager container not found")
	}
	if got, want := c.Resources.Requests.Cpu().String(), "50m"; got != want {
		t.Errorf("session-manager requests.cpu: got %q, want %q", got, want)
	}
	if got, want := c.Resources.Requests.Memory().String(), "128Mi"; got != want {
		t.Errorf("session-manager requests.memory: got %q, want %q", got, want)
	}
	if got, want := c.Resources.Limits.Cpu().String(), "500m"; got != want {
		t.Errorf("session-manager limits.cpu: got %q, want %q", got, want)
	}
	if got, want := c.Resources.Limits.Memory().String(), "512Mi"; got != want {
		t.Errorf("session-manager limits.memory: got %q, want %q", got, want)
	}
}

func TestBuildPodSpec_KoolnaCPULimitOverride_KeepsDefaultMemory(t *testing.T) {
	koolna := minimalKoolna()
	koolna.Spec.Resources = koolnav1alpha1.KoolnaResources{
		Koolna: &corev1.ResourceRequirements{
			Limits: corev1.ResourceList{
				corev1.ResourceCPU: resource.MustParse("2"),
			},
		},
	}
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	c := containerByName(pod, koolnaContainerName)
	if c == nil {
		t.Fatal("koolna container not found")
	}
	if got, want := c.Resources.Limits.Cpu().String(), "2"; got != want {
		t.Errorf("koolna limits.cpu override: got %q, want %q", got, want)
	}
	if got, want := c.Resources.Limits.Memory().String(), "8Gi"; got != want {
		t.Errorf("koolna limits.memory should retain default: got %q, want %q", got, want)
	}
	if got, want := c.Resources.Requests.Cpu().String(), "250m"; got != want {
		t.Errorf("koolna requests.cpu should retain default: got %q, want %q", got, want)
	}
}

func TestBuildPodSpec_SSHPubkeyMount(t *testing.T) {
	koolna := minimalKoolna()
	koolna.Spec.SSHPublicKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample test@example"
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	var vol *corev1.Volume
	for i := range pod.Spec.Volumes {
		if pod.Spec.Volumes[i].Name == SSHPubkeyVolumeName {
			vol = &pod.Spec.Volumes[i]
			break
		}
	}
	if vol == nil {
		t.Fatal("expected ssh-pubkey volume on pod spec")
	}
	if vol.ConfigMap == nil {
		t.Fatal("ssh-pubkey volume should be a ConfigMap source")
	}
	if got, want := vol.ConfigMap.Name, "test-ssh"; got != want {
		t.Errorf("ssh-pubkey ConfigMap name: got %q, want %q", got, want)
	}
	if vol.ConfigMap.Optional == nil || !*vol.ConfigMap.Optional {
		t.Error("ssh-pubkey ConfigMap should be Optional so clearing sshPublicKey does not brick pod restart")
	}

	sm := containerByName(pod, "session-manager")
	if sm == nil {
		t.Fatal("session-manager container not found")
	}
	var mount *corev1.VolumeMount
	for i := range sm.VolumeMounts {
		if sm.VolumeMounts[i].Name == SSHPubkeyVolumeName {
			mount = &sm.VolumeMounts[i]
			break
		}
	}
	if mount == nil {
		t.Fatal("session-manager should mount the ssh-pubkey volume")
	}
	if mount.MountPath != "/etc/koolna/ssh" {
		t.Errorf("ssh-pubkey mount path: got %q, want /etc/koolna/ssh", mount.MountPath)
	}
	if !mount.ReadOnly {
		t.Error("ssh-pubkey mount should be read-only")
	}

	for _, c := range pod.Spec.Containers {
		for _, e := range c.Env {
			if e.Name == "KOOLNA_SSH_PUBKEY" {
				t.Errorf("container %q still has KOOLNA_SSH_PUBKEY env var", c.Name)
			}
		}
	}
}

func TestBuildPodSpec_NoSSHPubkey_NoVolumeOrMount(t *testing.T) {
	koolna := minimalKoolna()
	pod := BuildPodSpec(koolna, "test-workspace", "test-cache", DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	for _, v := range pod.Spec.Volumes {
		if v.Name == SSHPubkeyVolumeName {
			t.Error("ssh-pubkey volume should not exist when sshPublicKey is empty")
		}
	}
	for _, c := range pod.Spec.Containers {
		for _, vm := range c.VolumeMounts {
			if vm.Name == SSHPubkeyVolumeName {
				t.Errorf("container %q has ssh-pubkey mount but sshPublicKey is empty", c.Name)
			}
		}
	}
}

func TestBuildPodSpec_CacheVolumeClaimName(t *testing.T) {
	koolna := minimalKoolna()
	cacheName := "my-custom-cache"
	pod := BuildPodSpec(koolna, "test-workspace", cacheName, DotfilesConfig{}, PodImages{GitClone: testGitCloneImage, SessionManager: testSessionManagerImage})

	for _, v := range pod.Spec.Volumes {
		if v.Name != CacheVolumeName {
			continue
		}
		if v.PersistentVolumeClaim == nil {
			t.Fatal("cache volume: PersistentVolumeClaim source is nil")
		}
		got := v.PersistentVolumeClaim.ClaimName
		if got != cacheName {
			t.Errorf("cache volume claim name: got %q, want %q", got, cacheName)
		}
		return
	}
	t.Error("cache volume not found in pod spec")
}
