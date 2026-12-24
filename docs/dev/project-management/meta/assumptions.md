# Assumption ledger

## 00029-operator-retain-pvc-data-loss-v1 (task 1)

- Tess: an "unrelated" owner is a different kind or a different Koolna name.
- Tess: a same-name Koolna owner reference with a stale UID is untested.
- Tess: the RBAC test requires the `update` verb on PVCs.
- Tess: the read-failure entries expect a Get call.
- Ivan: `handleDeletion` keeps Get-then-Delete, as the contract states.
