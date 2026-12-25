## 1: Move pod-spec builder to internal/podspec

- `phaseFromPodStatus`, `readyConditionFor` and `reconcileCredentials` stay where they are (later tasks move them).
- `fixtures_test.go` holds only the five listed fixtures.
- Added a one-line package comment to podspec.go, and updated moved comments to the new names.
