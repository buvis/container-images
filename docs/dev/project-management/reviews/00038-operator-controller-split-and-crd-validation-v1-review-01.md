---
prd: docs/dev/project-management/prds/wip/00038-operator-controller-split-and-crd-validation-v1.md
review: 1
date: 2026-12-26
head_sha: b399e164409be89bb491574689746bf26e85d7ac
codex_thread_id: 01a2b3ce-d8c1-7580-8651-72b0b982b288
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: 685b9f7e
  carl: 48c6f5f9
---

# Review: 00038-operator-controller-split-and-crd-validation-v1

Diff range: `b22cb16d2e918cabc5adf6c7f97e6d33dd3e6991..b399e164409be89bb491574689746bf26e85d7ac`, scoped to `apps/koolna-operator`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The frontend lens did not run; the range has no frontend file. The retry has dispatch row ca92befb.

Reviewed: full, tasks 1 to 5. Context pack: ok. The range also holds commits of PRDs 00033, 00041, 00043, 00049 and 00057, each with its own review. Alice and Bob were told that the target is aaba0834, 30c068c1, 47035a1b, 9494ca99 and 288782e2. Blake was not told, because the lens is blind.

Fail-first replay: the tool did not run (pytest only, this suite is Go). The orchestrator ran the check by hand after the reviewers reported: the controller suite at the reviewed HEAD, with the CRD YAML of `9494ca99^`, in a temporary worktree. 33 specs failed and 178 passed. The 33 are the four named admission tests (repo, branch, dotfilesRepo, dotfilesMethod), all 27 entries of the rejection table and both explicit-empty entries. With the committed CRD the whole gate passes. This closes R12. The tautological-shape check covered no file, because it reads only Python.

Not run: `make lint`, `make manifests` and `make generate` are refused in the sandbox. The user ran `make manifests generate fmt` for 9494ca99, and `git diff 9494ca99 HEAD` is empty for `apps/koolna-operator/api` and `apps/koolna-operator/config`.

Consolidation: the script ran and printed 17 rows. No row was changed by hand. R4 and R8 are the same point, and so are R6 and R16, and R7 and R17; the script kept them apart.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [1/3] | 🟡 | The webui writes the `<name>-git` and `<name>-env` Secrets before it creates the Koolna, so a CR that admission now rejects (for example repo `github.com/o/r`; I saw no frontend check on repo) leaves them behind, and a retry ignores AlreadyExists and keeps the old token and env vars (the ignore is older, admission rejection is a new trigger) | apps/koolna-webui/handlers/api.go:722 | 3 | BLAKE |
| R2 | [1/3] | 🟡 | The rejection table repeats a mutation closure for every value. Use `field, value string` entries with `unstructuredKoolna` and `unstructured.SetNestedField`, including the explicit-empty cases. Preserve the field-specific assertions. | apps/koolna-operator/internal/controller/koolna_controller_test.go:861 | 3 | BOB |
| R3 | [1/3] | ⚪ | `CLAUDE.md` still lists repo/branch/dotfilesMethod validation as an open gap ("Gap for repo/branch/dotfilesMethod → PRD 00038"), which 9494ca99 closes; drop that parenthetical | CLAUDE.md:14 | 3 | ALICE |
| R4 | [1/3] | ⚪ | Task 5 acceptance "`make lint` reports no new finding" is still unverified (refused in the sandbox); the CI job `koolna-operator-go` runs `make lint`, so close it on that result | .github/workflows/test.yaml:169 | 5 | ALICE |
| R5 | [1/3] | ⚪ | The newly exported symbols have no Go doc comments (`DotfilesConfig`, `ResolveRepoURL`, `BuildPodSpec`, `AuthSecretName` and others here, plus `ReadyConditionFor` and `PhaseFromPodStatus` in apps/koolna-operator/internal/status/phase.go:10); add one line each | apps/koolna-operator/internal/podspec/podspec.go:35 | general | ALICE |
| R6 | [1/3] | ⚪ | `BuildPodSpec` is about 170 lines, over the 50-line limit; it was moved as it was and this PRD requires a pure move, so no change is due in this cycle | apps/koolna-operator/internal/podspec/podspec.go:194 | 1 | ALICE |
| R7 | [1/3] | ⚪ | The test file is about 1980 lines, over the 800-line cap; it was already over before, and the new admission specs add to it (they could move to their own `_test.go` file) | apps/koolna-operator/internal/controller/koolna_controller_test.go:854 | 3 | ALICE |
| R8 | [1/3] | ⚪ | The `make lint` acceptance is unverified: I found no golangci-lint binary and the warden hook blocked `gofmt -l`; `go vet ./...` passes and the full suite result comes from the test gate | apps/koolna-operator/.golangci.yml:1 | 5 | BLAKE |
| R9 | [1/3] | ⚪ | The PRD allows no test line changes beyond the listed ones, but two PVC tests now run through a new fake client `storedBeforeMarkers` (also lines 264 and 311). The markers force this because `Create` would reject those objects, and the expected error matchers are unchanged, so this is a gap in the PRD rather than a code defect | apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:193 | 3 | BLAKE |
| R10 | [1/3] | ⚪ | The changelog bullet misses the required `**koolna-operator**:` prefix. Move `(BREAKING)` after the colon and explicitly require ratcheting to be enabled. | apps/koolna-operator/CHANGELOG.md:22 | 5 | BOB |
| R11 | [1/3] | ⚪ | Generated-file drift remains an open acceptance check. Run `make generate manifests` again with intended changes staged, then require an empty `git diff` and no unexpected `git status --short` entries. | N/A | 5 | BOB |
| R12 | [1/3] | ⚪ | The supplied passing gate does not establish fail-first behavior. In an isolated checkout, run the four admission rejection cases against the CRD from `9494ca99^`, confirm all four fail, then repeat with the generated CRD. | apps/koolna-operator/internal/controller/koolna_controller_test.go:755 | 3 | BOB |
| R13 | [1/3] | ⚪ | The prescribed HTTPS pattern accepts malformed hosts containing spaces. Both validation layers share this limitation. Tightening the pattern changes the approved input contract. | apps/koolna-operator/api/v1alpha1/koolna_types.go:38 | 3 | BOB |
| R14 | [1/3] | ⚪ | Positive admission cases and direct validation tests also pass against the previous implementation. They protect compatibility and existing controller behavior expressly required by the PRD, despite the literal R2 criterion. | apps/koolna-operator/internal/controller/koolna_controller_test.go:923 | 3 | BOB |
| R15 | [1/3] | ⚪ | Credential ordering discards both `ParseInt` errors. This behavior predates the extraction, and changing its ordering semantics exceeds the pure-move contract. | apps/koolna-operator/internal/controller/credentials.go:55 | 4 | BOB |
| R16 | [1/3] | ⚪ | `BuildPodSpec` and `reconcileCredentials` exceed the function-size limit. The binding extraction contract preserves their existing implementations. | apps/koolna-operator/internal/podspec/podspec.go:193 | general | BOB |
| R17 | [1/3] | ⚪ | The existing controller test file exceeds 800 lines. The design explicitly requires the new admission cases in that file and excludes broader restructuring. | apps/koolna-operator/internal/controller/koolna_controller_test.go:1791 | 3 | BOB |

## Alice

Five findings: R3, R4, R5, R6, R7.

R1: pass
R2: pass
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: pass
R11: pass
R12: fail
R13: fail

## Blake

Three findings: R1, R8, R9.

B1: pass
B2: pass
B3: pass
B4: pass
B5: pass
B6: pass
B7: pass
B8: pass
B9: pass
B10: pass
B11: pass
B12: pass
B13: pass
B14: pass
B15: pass
B16: fail
B17: pass
B18: pass
B19: pass

## Bob

FIX: R2, R10. VERIFY: R11, the lint check (the script did not print it as its own Bob row; it is the point of R4 and R8), R12. KNOWN: R13, R14, R15, R16, R17.

R1: pass
R2: fail
R3: pass
R4: pass
R6: pass
R7: fail
R8: pass
R9: pass
R10: fail
R11: pass
R12: fail
R13: fail

D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 17 findings
Tests: 295 passed, 0 failed, 0 skipped (reused from last-verification.json at 288782e)
