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
	"sort"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/buvis/koolna-operator/internal/podspec"
)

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
