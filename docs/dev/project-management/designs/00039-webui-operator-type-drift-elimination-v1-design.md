# Design: delete the dead webui type mirror and bind the phase union to the operator

## Architecture fit

Work lands in `apps/koolna-webui` only: the Go package `k8s` (REST/CR access) and the React frontend. The operator is read, never edited. Operator and webui stay code-independent (separate Go modules); the only new link is a test that reads the operator source file.

## Module placement

- Delete `apps/koolna-webui/k8s/types.go`.
- New `apps/koolna-webui/k8s/phases_sync_test.go` (package `k8s`).
- New, committed `apps/koolna-webui/frontend/src/api/phases.gen.ts`.
- Edit `apps/koolna-webui/frontend/src/api/koolna.ts` (line 1).
- Edit `apps/koolna-webui/frontend/src/components/KoolnaList.tsx` (lines 3-28).

No CHANGELOG entry: nothing user-visible changes.

## Interfaces & contracts

`phases.gen.ts`, exactly four lines plus a trailing newline:

```ts
// Code generated from apps/koolna-operator/api/v1alpha1/koolna_types.go. DO NOT EDIT.
// Refresh in apps/koolna-webui: go test -count=1 ./k8s/ -run TestKoolnaPhaseUnionMatchesOperator -update
export const KNOWN_KOOLNA_PHASES = ['Pending', 'PullingImage', 'Bootstrapping', 'Running', 'Suspended', 'Failed'] as const
export type KnownKoolnaPhase = (typeof KNOWN_KOOLNA_PHASES)[number]
```

`phases_sync_test.go`:

- `var update = flag.Bool("update", false, "rewrite phases.gen.ts")`
- `func TestKoolnaPhaseUnionMatchesOperator(t *testing.T)`
- Source: `../../koolna-operator/api/v1alpha1/koolna_types.go`. Target: `../frontend/src/api/phases.gen.ts`. Both relative to the package directory.
- Parse the source with `go/parser`. In file order, take every `const` spec whose declared type is the identifier `KoolnaPhase` and whose name starts with `KoolnaPhase`; unquote its string literal with `strconv.Unquote`.
- Fail with `t.Fatal` when the source cannot be parsed or yields zero phases (never write or accept an empty union).
- With `-update`: write the rendered content (mode `0o644`) and pass.
- Without: on any byte difference (a missing target counts as a difference) `t.Errorf` with the full expected content.

`koolna.ts`:

```ts
import type { KnownKoolnaPhase } from './phases.gen'

export type KoolnaPhase = KnownKoolnaPhase | (string & {})
```

`KoolnaList.tsx`: add `import type { KnownKoolnaPhase } from '../api/phases.gen'`; declare `bootstrappingStyle` above the map; then

```ts
const phaseBadgeStyles: Record<KnownKoolnaPhase, string> = {
  // five existing entries unchanged, plus:
  Bootstrapping: bootstrappingStyle,
}

function badgeStyle(phase: string): string {
  return Object.hasOwn(phaseBadgeStyles, phase)
    ? phaseBadgeStyles[phase as KnownKoolnaPhase]
    : bootstrappingStyle
}
```

This replaces the PRD's `??` expression: with `??`, a dynamic phase such as `constructor` resolves to an inherited property and skips the fallback the PRD requires. `Object.hasOwn` is available (`tsconfig.app.json` lib `ES2022`).

## Data flow

Runtime is unchanged: operator writes `status.phase` (a named constant or a dynamic bootstrap step), the webui API returns it as a string, `badgeStyle` picks the style. Build time: operator constants -> Go test -> `phases.gen.ts` -> `KnownKoolnaPhase` -> `tsc -b` requires a style for every member.

## Reuse inventory

- `bootstrappingStyle` (`KoolnaList.tsx:24`): reused for the `Bootstrapping` entry and the fallback.
- Go stdlib `go/parser`, `go/ast`, `flag`, `os`, `strconv`: no new dependency.
- Existing generator or golden-file test with `-update` in the webui: nothing found, greps tried: `golden|DO NOT EDIT|flag\.Bool\("update|phases?\.gen` over `apps/koolna-webui`.
- `go.mod` needs no change: `k8s.io/api` and `apimachinery` are still imported by `handlers/`.

## Alternatives considered

1. Smallest diff: add `'Bootstrapping'` to the hand-written union and the style map. It fixes today's drift but not the next one.
2. **Chosen** (user decision 2026-12-25): generated file checked by a Go test, plus `Record<KnownKoolnaPhase, string>`. The extra test and file buy a failure when the operator adds a phase.
3. Import operator types into the webui module, or generate at image build time. Rejected: different Go version and dependency graph; the frontend Docker stage copies only `frontend/`.

## Risks & edge cases

- CI runs no webui Go test, so the sync check runs locally and in the loop only (accepted in the PRD). The missing-style check runs in CI through the image build.
- The Go test cache does not track files outside the module: always run with `-count=1`.
- A phase constant declared without the explicit `KoolnaPhase` type is not collected; the operator declares all six with it.
- Likely next changes: a new operator phase (refresh, then add a style); a CI job for webui Go tests (works as is, needs a full checkout); a renamed operator types file (the test fails loudly at parse).

## Test strategy outline

- Sync test: passes on the committed file; remove `'Bootstrapping', ` and it fails printing the expected content; `-update` restores it with no diff.
- Type check: remove the `PullingImage` style entry, `npm run build` fails naming it; restore.
- `go build ./...`, `go vet ./...`, `go test -count=1 ./...`, `npm run build`, `npm run lint`.

## Review log

- non-blocker (d1): a typed constant without the `KoolnaPhase` name prefix (or the reverse) is skipped silently; collect on either and fail when only one holds.
- non-blocker (d1): `CLAUDE.md` webui guardrail still says the webui hand-mirrors `k8s/types.go`; stale after this change.
- non-blocker (d1): final checks omit `npm run test`; the unknown-phase fallback is verified by inspection only.
- question (d1): behavior for a matching constant whose value is not one string literal is unspecified.
- dispatch 1 (claude): cardinal-sin 0, blocker 0, non-blocker 3, question 1
- non-blocker (d2): `const KoolnaPhaseX = KoolnaPhase("X")` has no explicit AST type and is skipped; fail on unsupported declaration forms.
- question (d2): multiple names in one constant spec are unspecified.
- dispatch 2 (codex): cardinal-sin 0, blocker 1, non-blocker 1, question 1
- dispatch 3 (codex): cardinal-sin 0, blocker 0, non-blocker 0, question 0
