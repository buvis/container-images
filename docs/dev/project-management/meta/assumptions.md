## 2: Add the operator phase sync test and commit phases.gen.ts

- The test also uses `go/token`, `testing`, `strings` and `slices` (stdlib).
- A spec with several names is fatal when any name has the `KoolnaPhase` prefix.
- A target read error other than "not exist", and a failed `-update` write, are fatal.
- One test function only; the `t.Fatal` guards are not exercised by tests.
- `phases.gen.ts` was written with the test's `-update` flag.

## 3: Bind the frontend phase union and badge styles

- The existing `bootstrappingStyle` and `badgeStyle` declarations were moved and replaced, not duplicated.
