package controller

import (
	koolnav1alpha1 "github.com/buvis/koolna-operator/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// testGitCloneImage and testSessionManagerImage are placeholder pinned
// references. The real defaults flow from the koolna-images ConfigMap at
// runtime. Digests are padded to 64 hex chars so they match the CRD pattern and
// the runtime validator's expected format.
const testGitCloneImage = "ghcr.io/buvis/koolna-git-clone:test@sha256:dead000000000000000000000000000000000000000000000000000000000000"
const testSessionManagerImage = "ghcr.io/buvis/koolna-session-manager:test@sha256:beef000000000000000000000000000000000000000000000000000000000000"

const (
	sessionManagerContainerName = "session-manager"
	testEnvSecretRef            = "my-env"
	testSuffix                  = "-two"
	testTeam                    = "platform"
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
