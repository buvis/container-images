# Assumption ledger

## 1: Add ingress-only NetworkPolicy for koolna-webui (PRD 00035)

- Ivan: the wording of the changelog bullet is free.
- Ivan: the policy needs no labels or annotations.

## 3: Make ListBranches POST with a request-scoped token (PRD 00035)

- Tess: a token holding a newline is accepted and percent-encoded, not rejected.
- Tess: the handler still calls git when the request context is already cancelled; overlapping requests run in parallel.
- Ivan: a port-only host gets 400; bad JSON gets a fixed message; all bad-URL cases share one 400 message.
- Ivan: the changelog bullet also says that `GET /api/branches` is gone.
- Review (LOW, not fixed): `ListBranches` is over 50 lines; the request body has no size limit.

## 4: Send the typed git token from the Create form (PRD 00035)

- Tess: `listBranches` sends the token unchanged; only `fetchBranches` trims it.
- Ivan: a blur with an invalid repo also discards an in-flight listing response.
- Review (LOW, rejected): the extra test rows stay; each closes a gap the adversary showed.
- Not tested: the `KoolnaCreate.tsx` changes (vitest has no DOM).

## 5: Show server WebSocket error frames in the terminal (PRD 00035)

- Ivan: the wording of the `### Fixed` bullet is free.
- Tess: the socket is wired through `onmessage`; binary frames got no new test.

## 7: Branch loader that applies only the latest listing (PRD 00035 rework)

- Tess: a valid load does not clear the branches before the listing returns.
- Ivan: `useCallback` stays around `fetchBranches`.
- Not tested: the form's blur wiring (vitest has no DOM).
