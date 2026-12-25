# Assumption ledger

## 1: Add podInputHash helper and annotation key (PRD 00034)

- Tess: `spec.images` overrides do not affect the hash; the resolved `images` argument carries them.
- Ivan: the hashed struct's JSON keys are its Go field names; renaming one later changes every stored hash.

## 2: Recreate the pod when its input hash drifts (PRD 00034)

- Tess: a failed delete during drift makes Reconcile return an error carrying the underlying message.
- Tess: a change to the operator-level sidecar image counts as drift.
- Ivan: only the first listed pod is checked for termination and drift, as before.
- Ivan: a terminating pod returns before image resolution, so an image error does not surface until it is gone.

## 3: Converge the Service with CreateOrUpdate (PRD 00034)

- Tess: an extra selector key or port is removed on repair.
- Tess: an owner reference to this Koolna without `controller: true`, or with a stale UID, counts as not controlled.
- Note (Ivan): the controller does not watch Services, so drift is repaired on the next reconcile.

## 4: Keep last-observed status on transient errors (PRD 00034)

- Tess: "writes nothing" means the whole status is unchanged, including LastReconciled.
- Tess: an error flattened with `%v` is not transient; one inside `errors.Join` is.

## 6: Safe drift delete (PRD 00034 rework)

- Tess: a dry run that fails with anything but Invalid deletes the pod and Reconcile returns nil.
- Ivan: a labelled, uncontrolled pod that has the Koolna's own name stays; create fails AlreadyExists (transient, status not updated). Untested.
- Ivan: a failed UID precondition is returned as is (Conflict, transient).
- Orchestrator: suspended still deletes every labelled pod, including foreign ones (unchanged behavior).
