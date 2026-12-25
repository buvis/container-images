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

package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// DeletionPolicy governs how associated resources are handled when a Koolna is deleted.
type DeletionPolicy string

const (
	DeletionPolicyDelete DeletionPolicy = "Delete"
	DeletionPolicyRetain DeletionPolicy = "Retain"
)

// KoolnaSpec defines the desired state of Koolna
type KoolnaSpec struct {
	// +kubebuilder:validation:Pattern=`^(https://[^/]+/.+|[\w.-]+/[\w.-]+)$`
	Repo string `json:"repo"`

	// +kubebuilder:validation:Pattern=`^[\w./-]+$`
	Branch string `json:"branch"`

	GitSecretRef string `json:"gitSecretRef,omitempty"`
	EnvSecretRef string `json:"envSecretRef,omitempty"`

	// +optional
	// +kubebuilder:validation:Pattern=`^(https://[^/]+/.+|[\w.-]+/[\w.-]+)$`
	DotfilesRepo string `json:"dotfilesRepo,omitempty"`

	// +optional
	// +kubebuilder:validation:Enum=none;bare-git;clone;command
	DotfilesMethod string `json:"dotfilesMethod,omitempty"`

	DotfilesBareDir string            `json:"dotfilesBareDir,omitempty"`
	DotfilesCommand string            `json:"dotfilesCommand,omitempty"`
	InitCommand     string            `json:"initCommand,omitempty"`
	Shell           string            `json:"shell,omitempty"`
	SSHPublicKey    string            `json:"sshPublicKey,omitempty"`
	Image           string            `json:"image"`
	Storage         resource.Quantity `json:"storage"`

	// RunAsUser is the UID the koolna container runs as and that owns the
	// workspace/cache volumes. Must match the non-root user in the base image.
	// +optional
	// +kubebuilder:default=1000
	RunAsUser *int64 `json:"runAsUser,omitempty"`

	// Resources sets per-container resource requirements.
	// When a field is omitted, operator defaults apply:
	//   koolna:         requests cpu=250m memory=512Mi, limits cpu=6 memory=8Gi
	//   sessionManager: requests cpu=50m memory=128Mi, limits cpu=500m memory=512Mi
	// Overrides merge by key, so setting limits.cpu alone keeps default memory limits.
	// +optional
	Resources KoolnaResources `json:"resources,omitempty"`

	// Images overrides the operator-managed container image references.
	// When a field is omitted, the default from the koolna-images ConfigMap
	// (loaded by the operator at startup) is used. Per-CR overrides are
	// intended for testing pinned digests; production deployments should
	// rely on the ConfigMap-driven defaults.
	// +optional
	Images *KoolnaImages `json:"images,omitempty"`

	Suspended      bool           `json:"suspended,omitempty"`
	DeletionPolicy DeletionPolicy `json:"deletionPolicy,omitempty"`

	// CacheSize is the storage capacity for the persistent cache volume.
	// +optional
	// +kubebuilder:default="5Gi"
	CacheSize *resource.Quantity `json:"cacheSize,omitempty"`

	// CacheStorageClass overrides the default storage class for the cache PVC.
	// +optional
	CacheStorageClass *string `json:"cacheStorageClass,omitempty"`
}

// KoolnaResources holds per-container resource overrides. Each field merges
// with operator defaults: set only the keys that should differ from default.
type KoolnaResources struct {
	// Koolna overrides resource requirements for the main `koolna` container.
	// +optional
	Koolna *corev1.ResourceRequirements `json:"koolna,omitempty"`

	// SessionManager overrides resource requirements for the `session-manager` sidecar.
	// +optional
	SessionManager *corev1.ResourceRequirements `json:"sessionManager,omitempty"`
}

// KoolnaImages overrides the operator-managed container image references on
// a per-CR basis. Each field accepts a digest-pinned image reference of the
// form `repo:tag@sha256:<64hex>`. When unset or empty, the operator falls
// back to the value loaded from the koolna-images ConfigMap at startup.
// Used primarily for testing pinned digests; routine bumps go through the
// ConfigMap so Renovate can track them.
type KoolnaImages struct {
	// GitClone overrides the koolna-git-clone init-container image.
	// Must be a digest-pinned reference (`repo:tag@sha256:<64hex>`); bare
	// tags such as `:latest` are rejected at admission time.
	// +optional
	// +kubebuilder:validation:Pattern=`^(?:[a-zA-Z0-9.-]+(?::[0-9]+)?/)?[a-zA-Z0-9./_-]+:[a-zA-Z0-9._-]+@sha256:[a-f0-9]{64}$`
	GitClone *string `json:"gitClone,omitempty"`

	// SessionManager overrides the koolna-session-manager sidecar image.
	// Must be a digest-pinned reference (`repo:tag@sha256:<64hex>`); bare
	// tags such as `:latest` are rejected at admission time.
	// +optional
	// +kubebuilder:validation:Pattern=`^(?:[a-zA-Z0-9.-]+(?::[0-9]+)?/)?[a-zA-Z0-9./_-]+:[a-zA-Z0-9._-]+@sha256:[a-f0-9]{64}$`
	SessionManager *string `json:"sessionManager,omitempty"`
}

// KoolnaPhase indicates the current lifecycle phase of a Koolna.
type KoolnaPhase string

const (
	KoolnaPhasePending       KoolnaPhase = "Pending"
	KoolnaPhasePullingImage  KoolnaPhase = "PullingImage"
	KoolnaPhaseBootstrapping KoolnaPhase = "Bootstrapping"
	KoolnaPhaseRunning       KoolnaPhase = "Running"
	KoolnaPhaseSuspended     KoolnaPhase = "Suspended"
	KoolnaPhaseFailed        KoolnaPhase = "Failed"
)

// Reason values for the Bootstrapped condition Type. Distinct from the
// Ready condition's reasons so consumers can distinguish "Pod not yet
// running" (Ready=False, Reason=Pending) from "Pod started but bootstrap
// blew up" (Bootstrapped=False, Reason=BootstrapFailed).
//
// ReasonOOMKilled and ReasonContainerTerminated surface abnormal
// container terminations that bootstrap.sh's EXIT trap cannot observe
// from the dying process (see PRD 00024). The reconciler reads them
// from `Pod.Status.ContainerStatuses[].LastTerminationState.Terminated`.
const (
	ReasonBootstrapped        = "Bootstrapped"
	ReasonBootstrapFailed     = "BootstrapFailed"
	ReasonBootstrapping       = "Bootstrapping"
	ReasonOOMKilled           = "OOMKilled"
	ReasonContainerTerminated = "ContainerTerminated"
)

// KoolnaStatus defines the observed state of Koolna.
type KoolnaStatus struct {
	// Phase is the current lifecycle phase of the Koolna resource.
	Phase KoolnaPhase `json:"phase,omitempty"`

	// IP is the current IP address of the running Koolna pod.
	IP string `json:"ip,omitempty"`

	// PodName is the name of the active pod for the Koolna instance.
	PodName string `json:"podName,omitempty"`

	// PVCName is the name of the persistent volume claim used by the Koolna workspace.
	PVCName string `json:"pvcName,omitempty"`

	// CachePVCName is the name of the persistent volume claim used for the cache volume.
	CachePVCName string `json:"cachePvcName,omitempty"`

	// ServiceName is the load balancer or clusterIP service fronting the Koolna pod.
	ServiceName string `json:"serviceName,omitempty"`

	// CurrentBranch reflects the branch currently checked out inside the pod.
	CurrentBranch string `json:"currentBranch,omitempty"`

	// LastReconciled marks the most recent reconcile timestamp.
	LastReconciled metav1.Time `json:"lastReconciled,omitempty"`

	// LastError contains the last error encountered by the reconciler.
	LastError string `json:"lastError,omitempty"`

	// conditions represent the current state of the Koolna resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state
	//
	// The status of each condition is one of True, False, or Unknown.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Phase",type="string",JSONPath=".status.phase"
// +kubebuilder:printcolumn:name="Repo",type="string",JSONPath=".spec.repo"
// +kubebuilder:printcolumn:name="Branch",type="string",JSONPath=".spec.branch"
// +kubebuilder:printcolumn:name="Bootstrapped",type="string",JSONPath=".status.conditions[?(@.type==\"Bootstrapped\")].status"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// Koolna is the Schema for the koolnas API
type Koolna struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of Koolna
	// +required
	Spec KoolnaSpec `json:"spec"`

	// status defines the observed state of Koolna
	// +optional
	Status KoolnaStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// KoolnaList contains a list of Koolna
type KoolnaList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Koolna `json:"items"`
}

// Type registration moved to groupversion_info.go's addKnownTypes after the
// migration from controller-runtime's deprecated scheme.Builder to
// k8s.io/apimachinery's runtime.NewSchemeBuilder.
