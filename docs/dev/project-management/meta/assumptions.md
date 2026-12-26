## 1: Keep the drifted pod unless the replacement clears after the delete

- The status before the edit is seeded (phase Running, non-empty LastError), so that "unchanged" and "Failed" are both real changes to detect.
- A webhook outage and a non-Forbidden "exceeded quota" error count as non-transient (phase Failed).
- The non-Forbidden "exceeded quota" error is `apierrors.NewBadRequest`.
