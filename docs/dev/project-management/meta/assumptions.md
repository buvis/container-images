## 00060: report a refused edit without losing the pod

- Task 1: a kept Pending pod reports a phase other than Running and Failed.
- Task 1: "Ready agrees with the phase" means Ready is True only when the phase is Running.
- Task 1: a transient error leaves the whole status struct unchanged.
- Task 1: when the Service fails during a refusal, the refusal is logged as "unable to reconcile pod".
