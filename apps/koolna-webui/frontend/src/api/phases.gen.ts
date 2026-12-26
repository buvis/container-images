// Code generated from apps/koolna-operator/api/v1alpha1/koolna_types.go. DO NOT EDIT.
// Refresh in apps/koolna-webui: go test -count=1 ./k8s/ -run TestKoolnaPhaseUnionMatchesOperator -update
export const KNOWN_KOOLNA_PHASES = ['Pending', 'PullingImage', 'Bootstrapping', 'Running', 'Suspended', 'Failed'] as const
export type KnownKoolnaPhase = (typeof KNOWN_KOOLNA_PHASES)[number]
