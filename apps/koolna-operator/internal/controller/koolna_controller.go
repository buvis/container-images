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
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
	"github.com/buvis/koolna-operator/internal/podspec"
	"github.com/buvis/koolna-operator/internal/status"
)

const finalizerName = "koolna.buvis.net/finalizer"

// KoolnaReconciler reconciles a Koolna object
type KoolnaReconciler struct {
	client.Client
	Scheme *runtime.Scheme

	// GitCloneImage is the default reference for the koolna-git-clone init
	// container, loaded from the KOOLNA_GIT_CLONE_IMAGE env var at startup.
	// Per-CR Spec.Images.GitClone overrides this value when set.
	GitCloneImage string

	// SessionManagerImage is the default reference for the
	// koolna-session-manager sidecar, loaded from the
	// KOOLNA_SESSION_MANAGER_IMAGE env var at startup. Per-CR
	// Spec.Images.SessionManager overrides this value when set.
	SessionManagerImage string
}

// +kubebuilder:rbac:groups=koolna.buvis.net,resources=koolnas,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=koolna.buvis.net,resources=koolnas/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=koolna.buvis.net,resources=koolnas/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=persistentvolumeclaims,verbs=get;list;watch;create;update;delete
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;patch;delete

// Reconcile ensures the cluster state matches the desired Koolna spec by
// managing the PVC, Pod, and Service lifecycle for each Koolna instance.
func (r *KoolnaReconciler) Reconcile(ctx context.Context, req ctrl.Request) (result ctrl.Result, err error) {
	log := logf.FromContext(ctx)

	var koolna koolnav1alpha1.Koolna
	if err = r.Get(ctx, req.NamespacedName, &koolna); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		log.Error(err, "unable to fetch Koolna", "name", req.NamespacedName)
		return ctrl.Result{}, err
	}

	svcName := koolna.Name
	var (
		pvcName      string
		cachePVCName string
		pod          *corev1.Pod
	)

	// Handle deletion
	if !koolna.DeletionTimestamp.IsZero() {
		if controllerutil.ContainsFinalizer(&koolna, finalizerName) {
			if err = r.handleDeletion(ctx, &koolna); err != nil {
				log.Error(err, "unable to handle deletion", "name", req.NamespacedName)
				return ctrl.Result{}, err
			}
			controllerutil.RemoveFinalizer(&koolna, finalizerName)
			if err = r.Update(ctx, &koolna); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	// Add finalizer if missing
	if !controllerutil.ContainsFinalizer(&koolna, finalizerName) {
		controllerutil.AddFinalizer(&koolna, finalizerName)
		if err = r.Update(ctx, &koolna); err != nil {
			return ctrl.Result{}, err
		}
	}

	defer func() {
		if statusErr := r.updateStatus(ctx, &koolna, pod, pvcName, cachePVCName, svcName, err); statusErr != nil {
			log.Error(statusErr, "unable to update Koolna status")
			if err == nil {
				err = statusErr
			}
		}
	}()

	// Release before validation so a Koolna with an invalid spec is migrated too.
	if err = r.releasePVCs(ctx, &koolna); err != nil {
		log.Error(err, "unable to release PVCs", "name", req.NamespacedName)
		return ctrl.Result{}, err
	}

	if err = validateSpec(koolna.Spec); err != nil {
		return ctrl.Result{}, err
	}

	if !strings.HasPrefix(koolna.Spec.Repo, "https://") {
		log.Info("repo uses legacy owner/repo format, use full URL instead", "repo", koolna.Spec.Repo)
	}
	if koolna.Spec.DotfilesRepo != "" && !strings.HasPrefix(koolna.Spec.DotfilesRepo, "https://") {
		log.Info("dotfilesRepo uses legacy owner/repo format, use full URL instead", "dotfilesRepo", koolna.Spec.DotfilesRepo)
	}

	pvc, err := r.reconcilePVC(ctx, &koolna)
	if err != nil {
		log.Error(err, "unable to reconcile PVC", "name", req.NamespacedName)
		return ctrl.Result{}, err
	}

	if pvc != nil {
		pvcName = pvc.Name
	}

	cachePVC, err := r.reconcileCachePVC(ctx, &koolna)
	if err != nil {
		log.Error(err, "unable to reconcile cache PVC", "name", req.NamespacedName)
		return ctrl.Result{}, err
	}

	if cachePVC != nil {
		cachePVCName = cachePVC.Name
	}

	if err = r.reconcileSSHConfigMap(ctx, &koolna); err != nil {
		log.Error(err, "unable to reconcile SSH ConfigMap", "name", req.NamespacedName)
		return ctrl.Result{}, err
	}

	pod, err = r.reconcilePod(ctx, &koolna, pvcName, cachePVCName)
	if err != nil {
		log.Error(err, "unable to reconcile pod", "name", req.NamespacedName)
		return ctrl.Result{}, err
	}

	if _, err = r.reconcileService(ctx, &koolna); err != nil {
		log.Error(err, "unable to reconcile service", "name", req.NamespacedName)
		return ctrl.Result{}, err
	}

	if credErr := r.reconcileCredentials(ctx, koolna.Namespace); credErr != nil {
		log.Error(credErr, "unable to reconcile credentials")
	}

	result = ctrl.Result{RequeueAfter: 60 * time.Second}
	return result, nil
}

func (r *KoolnaReconciler) updateStatus(ctx context.Context, koolna *koolnav1alpha1.Koolna, pod *corev1.Pod, pvcName, cachePVCName, svcName string, reconcileErr error) error {
	if isTransientError(reconcileErr) {
		return nil
	}
	koolna.Status.PVCName = pvcName
	koolna.Status.CachePVCName = cachePVCName
	koolna.Status.ServiceName = svcName
	koolna.Status.CurrentBranch = koolna.Spec.Branch
	koolna.Status.LastReconciled = metav1.Now()

	condition := metav1.Condition{
		Type:               "Ready",
		ObservedGeneration: koolna.Generation,
	}

	if reconcileErr != nil {
		koolna.Status.LastError = reconcileErr.Error()
		koolna.Status.Phase = koolnav1alpha1.KoolnaPhaseFailed
		koolna.Status.PodName = ""
		koolna.Status.IP = ""
		condition.Status = metav1.ConditionFalse
		condition.Reason = "ReconcileFailed"
		condition.Message = reconcileErr.Error()
		meta.SetStatusCondition(&koolna.Status.Conditions, condition)
		return r.Status().Update(ctx, koolna)
	}

	koolna.Status.LastError = ""
	if koolna.Spec.Suspended {
		koolna.Status.Phase = koolnav1alpha1.KoolnaPhaseSuspended
		koolna.Status.PodName = ""
		koolna.Status.IP = ""
	} else if pod != nil {
		koolna.Status.PodName = pod.Name
		koolna.Status.IP = pod.Status.PodIP
		koolna.Status.Phase = phaseFromPodStatus(pod)
	} else {
		koolna.Status.PodName = ""
		koolna.Status.IP = ""
		koolna.Status.Phase = koolnav1alpha1.KoolnaPhasePending
	}

	condition.Status, condition.Reason, condition.Message = readyConditionFor(koolna.Status.Phase)

	meta.SetStatusCondition(&koolna.Status.Conditions, condition)
	meta.SetStatusCondition(&koolna.Status.Conditions, status.BootstrappedCondition(pod, koolna.Status.Phase, koolna.Generation))
	return r.Status().Update(ctx, koolna)
}

func readyConditionFor(phase koolnav1alpha1.KoolnaPhase) (metav1.ConditionStatus, string, string) {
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

func phaseFromPodStatus(pod *corev1.Pod) koolnav1alpha1.KoolnaPhase {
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

func (r *KoolnaReconciler) handleDeletion(ctx context.Context, koolna *koolnav1alpha1.Koolna) error {
	// Pod and Service are deleted by owner reference GC
	// PVCs: check deletionPolicy (the CRD has no default, empty means Delete)
	if koolna.Spec.DeletionPolicy == koolnav1alpha1.DeletionPolicyDelete || koolna.Spec.DeletionPolicy == "" {
		for _, name := range []string{workspacePVCName(koolna), cachePVCName(koolna)} {
			// No Get first: a PVC the cache has not seen yet would leak.
			pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: koolna.Namespace}}
			if err := client.IgnoreNotFound(r.Delete(ctx, pvc)); err != nil {
				return err
			}
		}
		return nil
	}
	return r.releasePVCs(ctx, koolna)
}

// releasePVCs removes the Koolna owner reference that older operator versions
// set on the PVCs. With it, Kubernetes GC deletes the PVCs together with the
// Koolna regardless of deletionPolicy.
func (r *KoolnaReconciler) releasePVCs(ctx context.Context, koolna *koolnav1alpha1.Koolna) error {
	for _, name := range []string{workspacePVCName(koolna), cachePVCName(koolna)} {
		pvc := &corev1.PersistentVolumeClaim{}
		if err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: koolna.Namespace}, pvc); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return err
		}
		if err := r.releasePVC(ctx, koolna, pvc); err != nil {
			return err
		}
	}
	return nil
}

func (r *KoolnaReconciler) releasePVC(ctx context.Context, koolna *koolnav1alpha1.Koolna, pvc *corev1.PersistentVolumeClaim) error {
	owned, err := controllerutil.HasOwnerReference(pvc.OwnerReferences, koolna, r.Scheme)
	if err != nil || !owned {
		return err
	}
	if err := controllerutil.RemoveOwnerReference(koolna, pvc, r.Scheme); err != nil {
		return err
	}
	return r.Update(ctx, pvc)
}

func (r *KoolnaReconciler) reconcilePVC(ctx context.Context, koolna *koolnav1alpha1.Koolna) (*corev1.PersistentVolumeClaim, error) {
	pvcName := workspacePVCName(koolna)
	pvc := &corev1.PersistentVolumeClaim{}

	err := r.Get(ctx, types.NamespacedName{Name: pvcName, Namespace: koolna.Namespace}, pvc)
	if err == nil {
		return pvc, nil
	}

	if !apierrors.IsNotFound(err) {
		return nil, err
	}

	pvc = &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      pvcName,
			Namespace: koolna.Namespace,
			Labels: map[string]string{
				"koolna.buvis.net/name": koolna.Name,
			},
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{
				corev1.ReadWriteOnce,
			},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: koolna.Spec.Storage,
				},
			},
		},
	}

	if err := r.Create(ctx, pvc); err != nil {
		return nil, err
	}

	return pvc, nil
}

func (r *KoolnaReconciler) reconcileCachePVC(ctx context.Context, koolna *koolnav1alpha1.Koolna) (*corev1.PersistentVolumeClaim, error) {
	name := cachePVCName(koolna)
	pvc := &corev1.PersistentVolumeClaim{}

	err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: koolna.Namespace}, pvc)
	if err == nil {
		return pvc, nil
	}

	if !apierrors.IsNotFound(err) {
		return nil, err
	}

	cacheSize := resource.MustParse("5Gi")
	if koolna.Spec.CacheSize != nil {
		cacheSize = *koolna.Spec.CacheSize
	}

	pvc = &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: koolna.Namespace,
			Labels: map[string]string{
				"koolna.buvis.net/name": koolna.Name,
			},
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{
				corev1.ReadWriteOnce,
			},
			StorageClassName: koolna.Spec.CacheStorageClass,
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: cacheSize,
				},
			},
		},
	}

	if err := r.Create(ctx, pvc); err != nil {
		return nil, err
	}

	return pvc, nil
}

func (r *KoolnaReconciler) reconcileService(ctx context.Context, koolna *koolnav1alpha1.Koolna) (*corev1.Service, error) {
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      koolna.Name,
			Namespace: koolna.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		if svc.ResourceVersion != "" && !metav1.IsControlledBy(svc, koolna) {
			return fmt.Errorf("service %q exists and is not controlled by this Koolna", svc.Name)
		}
		if svc.Labels == nil {
			svc.Labels = map[string]string{}
		}
		svc.Labels["koolna.buvis.net/name"] = koolna.Name
		svc.Spec.Type = corev1.ServiceTypeClusterIP
		svc.Spec.Selector = map[string]string{
			"koolna.buvis.net/name": koolna.Name,
		}
		svc.Spec.Ports = []corev1.ServicePort{
			{
				Name:       "http",
				Port:       3000,
				TargetPort: intstr.FromInt(3000),
				Protocol:   corev1.ProtocolTCP,
			},
			{
				Name:       "ssh",
				Port:       2222,
				TargetPort: intstr.FromInt(2222),
				Protocol:   corev1.ProtocolTCP,
			},
		}
		return controllerutil.SetControllerReference(koolna, svc, r.Scheme)
	})
	if err != nil {
		return nil, err
	}

	return svc, nil
}

// reconcileSSHConfigMap manages a per-Koolna ConfigMap that carries the
// authorized_keys payload for the session-manager's sshd. When sshPublicKey
// is empty, any existing ConfigMap is deleted so the pod spec can drop the
// volume mount without leaving stale cluster state.
func (r *KoolnaReconciler) reconcileSSHConfigMap(ctx context.Context, koolna *koolnav1alpha1.Koolna) error {
	name := podspec.SSHConfigMapName(koolna)
	key := types.NamespacedName{Name: name, Namespace: koolna.Namespace}

	if koolna.Spec.SSHPublicKey == "" {
		existing := &corev1.ConfigMap{}
		if err := r.Get(ctx, key, existing); err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			return err
		}
		if err := r.Delete(ctx, existing); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		return nil
	}

	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: koolna.Namespace,
		},
	}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, cm, func() error {
		if cm.Labels == nil {
			cm.Labels = map[string]string{}
		}
		cm.Labels["koolna.buvis.net/name"] = koolna.Name
		cm.Data = map[string]string{
			"authorized_keys": koolna.Spec.SSHPublicKey + "\n",
		}
		return controllerutil.SetControllerReference(koolna, cm, r.Scheme)
	})
	return err
}

func (r *KoolnaReconciler) reconcilePod(ctx context.Context, koolna *koolnav1alpha1.Koolna, pvcName, cachePVCName string) (*corev1.Pod, error) {
	pods, err := r.listPods(ctx, koolna)
	if err != nil {
		return nil, err
	}

	if koolna.Spec.Suspended {
		for _, pod := range pods.Items {
			if err := r.Delete(ctx, &pod); err != nil && !apierrors.IsNotFound(err) {
				return nil, err
			}
		}
		return nil, nil
	}

	current := controlledPod(pods.Items, koolna)
	// A terminating pod still holds the name, so wait until it is gone.
	if current != nil && !current.DeletionTimestamp.IsZero() {
		return nil, nil
	}

	images, err := r.resolvePodImages(koolna)
	if err != nil {
		return nil, err
	}
	hash := podInputHash(koolna, images)
	if current != nil && current.Annotations[podInputHashAnnotation] == hash {
		return current, nil
	}

	pod := podspec.BuildPodSpec(koolna, pvcName, cachePVCName, podspec.DotfilesConfigFromSpec(koolna.Spec), images)
	pod.Annotations = map[string]string{podInputHashAnnotation: hash}
	if err := controllerutil.SetControllerReference(koolna, pod, r.Scheme); err != nil {
		return nil, err
	}

	// A drifted pod is only deleted here; a later reconcile creates its replacement.
	if current != nil {
		return nil, r.deleteDriftedPod(ctx, current, pod)
	}

	if err := r.Create(ctx, pod); err != nil {
		return nil, err
	}

	return pod, nil
}

var (
	validURLPattern    = regexp.MustCompile(`^https://[^/]+/.+$`)
	validLegacyPattern = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)
	validBranchPattern = regexp.MustCompile(`^[\w./-]+$`)
)

func validateSpec(spec koolnav1alpha1.KoolnaSpec) error {
	if !validURLPattern.MatchString(spec.Repo) && !validLegacyPattern.MatchString(spec.Repo) {
		return fmt.Errorf("invalid repo format %q: use https://host/owner/repo or owner/repo", spec.Repo)
	}
	if !validBranchPattern.MatchString(spec.Branch) {
		return fmt.Errorf("invalid branch format %q", spec.Branch)
	}
	if spec.DotfilesRepo != "" && !validURLPattern.MatchString(spec.DotfilesRepo) && !validLegacyPattern.MatchString(spec.DotfilesRepo) {
		return fmt.Errorf("invalid dotfilesRepo format %q: use https://host/owner/repo or owner/repo", spec.DotfilesRepo)
	}
	switch spec.DotfilesMethod {
	case "", podspec.DotfilesMethodNone:
	case podspec.DotfilesMethodBareGit, podspec.DotfilesMethodClone:
		if spec.DotfilesRepo == "" {
			return fmt.Errorf("dotfilesMethod %q requires dotfilesRepo", spec.DotfilesMethod)
		}
	case podspec.DotfilesMethodCommand:
		if spec.DotfilesCommand == "" {
			return fmt.Errorf("dotfilesMethod %q requires dotfilesCommand", podspec.DotfilesMethodCommand)
		}
	default:
		return fmt.Errorf("invalid dotfilesMethod %q: must be %s, %s, %s, or %s", spec.DotfilesMethod, podspec.DotfilesMethodNone, podspec.DotfilesMethodBareGit, podspec.DotfilesMethodClone, podspec.DotfilesMethodCommand)
	}
	if spec.SSHPublicKey != "" && strings.ContainsAny(spec.SSHPublicKey, "\n\r") {
		return fmt.Errorf("invalid sshPublicKey: must not contain newlines")
	}
	return nil
}

func workspacePVCName(koolna *koolnav1alpha1.Koolna) string {
	return koolna.Name + "-workspace"
}

func cachePVCName(koolna *koolnav1alpha1.Koolna) string {
	return koolna.Name + "-cache"
}

func (r *KoolnaReconciler) reconcileCredentials(ctx context.Context, namespace string) error {
	secrets := &corev1.SecretList{}
	if err := r.List(ctx, secrets,
		client.InNamespace(namespace),
		client.MatchingLabels{"koolna.buvis.net/type": "credentials"},
	); err != nil {
		return err
	}

	if len(secrets.Items) == 0 {
		existing := &corev1.Secret{}
		err := r.Get(ctx, types.NamespacedName{Name: podspec.SharedSecretName, Namespace: namespace}, existing)
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return r.Delete(ctx, existing)
	}

	sort.Slice(secrets.Items, func(i, j int) bool {
		ri, _ := strconv.ParseInt(secrets.Items[i].ResourceVersion, 10, 64)
		rj, _ := strconv.ParseInt(secrets.Items[j].ResourceVersion, 10, 64)
		if ri == rj {
			return secrets.Items[i].Name < secrets.Items[j].Name
		}
		return ri < rj
	})

	merged := make(map[string][]byte)
	for _, s := range secrets.Items {
		for k, v := range s.Data {
			merged[k] = v
		}
	}

	existing := &corev1.Secret{}
	err := r.Get(ctx, types.NamespacedName{Name: podspec.SharedSecretName, Namespace: namespace}, existing)
	if apierrors.IsNotFound(err) {
		shared := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      podspec.SharedSecretName,
				Namespace: namespace,
				Labels: map[string]string{
					"koolna.buvis.net/type": "shared-credentials",
				},
			},
			Data: merged,
		}
		return r.Create(ctx, shared)
	}
	if err != nil {
		return err
	}

	existing.Data = merged
	if existing.Labels == nil {
		existing.Labels = make(map[string]string)
	}
	existing.Labels["koolna.buvis.net/type"] = "shared-credentials"
	return r.Update(ctx, existing)
}

// SetupWithManager sets up the controller with the Manager.
func (r *KoolnaReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&koolnav1alpha1.Koolna{}).
		Owns(&corev1.Pod{}).
		Named("koolna").
		Complete(r)
}
