## 00060: report a refused edit without losing the pod

- Task 1: a kept Pending pod reports a phase other than Running and Failed.
- Task 1: "Ready agrees with the phase" means Ready is True only when the phase is Running.
- Task 1: a transient error leaves the whole status struct unchanged.
- Task 1: when the Service fails during a refusal, the refusal is logged as "unable to reconcile pod".
- Task 2: an empty or missing `status.lastError` means no `lastError` key in any phase; the text is returned unchanged.
- Task 2: the mobile badge keeps its `shrink-0` class inside the new wrapper.
- Task 2: the new error text was not checked in a browser (built and linted only).
- Task 4: a rejected repo's username is kept out of the error too, also when the value does not parse as a URL.
