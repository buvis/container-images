# Unjam the Renovate dependency pipeline

> v2 supersedes v1. v1's problem statement was written from inference, not from CI logs.
> Every claim below is quoted from a real failing run on 2026-07-14.

## Problem

Renovate Test runs have been red for ~10 consecutive runs since 2026-07-07, so no
dependency update can merge and the fleet is drifting off current base images.
**Three independent failures** cause it, plus **one latent trap** that has not fired yet.

### 1. koolna-node / koolna-dev: pnpm cannot install (structural)

Blocks PRs #526, #512, #502. Run 29302328419:

```
mise ERROR Failed to install aqua:pnpm/pnpm@10.33.4: HTTP status client error
(404 Not Found) for url (https://api.github.com/repos/pnpm/pnpm/releases/tags/10.33.4):
no asset found: pnpm-linux-x64.tar.gz
```

mise resolves `pnpm` through the **aqua** backend. The aqua registry baked into the
pinned mise (`MISE_VERSION=2026.5.1`, `base/koolna-base/Dockerfile:28`) maps pnpm to a
GitHub release asset (`pnpm-linux-x64.tar.gz`) that upstream does not publish for these
releases. Because stack Dockerfiles digest-pin `koolna-base:latest@sha256:...`, the stale
registry is what evaluates every new pnpm version. **Every pnpm bump fails, forever**,
until the backend stops depending on GitHub asset shape.

### 2. mopidy: pip cannot replace an apt-owned package (drift)

Blocks PR #516 (and any PR touching `.github/workflows`, which rebuilds every image).
Run 29320683155:

```
Attempting uninstall: typing-extensions
  Found existing installation: typing_extensions 4.13.2
error: uninstall-no-record-file
× Cannot uninstall typing_extensions 4.13.2
╰─> The package's contents are unknown: no RECORD file was found for typing_extensions.
hint: The package was installed by debian.
```

`apps/mopidy/Dockerfile:73-86` runs an **unpinned** `pip install --break-system-packages`
of 12 Mopidy plugins. Their dependency closure now wants a newer `typing_extensions` than
the apt-installed `python3-typing-extensions`. pip tries to uninstall the Debian copy,
which has no RECORD file, and dies. Unpinned resolution means upstream drift lands
directly on master.

### 3. exchanger: esrap 2.2.13 emits invalid JavaScript (upstream regression)

Blocks PR #536 (lock-file maintenance). Run 29302425675:

```
[PARSE_ERROR] Error: Expected `,` or `)` but found `?`
  ╭─[ src/routes/rates/+page.svelte:59:34 ]
59 │     async function loadHistory(from?, to?) {
```

Our source is valid TypeScript (`from?: string, to?: string` inside `<script lang="ts">`).
`esrap` is Svelte's **code printer**: it prints JS from the type-stripped AST. Version
**2.2.13 strips the type annotation but leaves the optional-parameter `?` marker**, so it
emits `loadHistory(from?, to?)` — not valid JavaScript — and rolldown rejects it.

Bisected locally against the refreshed lockfile (each row verified with `npm ls`):

| esrap | @sveltejs/acorn-typescript | `npm run build` |
|---|---|---|
| 2.2.13 | 1.0.11 | fails |
| 2.2.13 | 1.0.10 | fails |
| **2.2.11** | **1.0.11** | **green** |

esrap is the sole cause. `apps/exchanger/frontend/src/routes/rates/+page.svelte:58` is the
only optional-parameter signature in any `.svelte` file in the repo, which is why clara and
koolna-webui stay green.

### 4. cargo-binstall version/checksum pairing (latent trap — not currently failing)

`base/koolna-rust/Dockerfile:22-23` and `base/koolna-dev/Dockerfile:33-34` pair a
Renovate-tracked `ARG CARGO_BINSTALL_VERSION` with a **static** `ARG CARGO_BINSTALL_SHA256`
verified by `sha256sum -c`. Renovate can bump the version but cannot compute the new
script's hash, so the next cargo-binstall release **will** jam the queue the same way.
No such bump is open today — this is prevention, not a live fix.

## Solution

1. **pnpm**: install via mise's `npm:` backend (`"npm:pnpm"`), which resolves from the npm
   registry instead of a GitHub release asset. The repo already uses this backend
   (`"npm:@github/copilot"`, `"npm:pake-cli"`) and Renovate already bumps it (PR #526 bumps
   `npm:pake-cli`), so tracking is proven, not assumed.
2. **mopidy**: pin the plugin set in a Renovate-tracked `requirements.txt` and install with
   `--ignore-installed`, so pip stops trying to uninstall apt-owned packages.
3. **exchanger**: pin `esrap` to 2.2.11 via an npm `overrides` entry until upstream fixes
   the printer. Renovate keeps offering the bump; we take it when it's fixed.
4. **cargo-binstall**: remove the version+static-hash pairing (vendor the installer or pin
   by immutable commit SHA) in both koolna-rust and koolna-dev.

## Requirements

### Must have
- A pnpm bump installs without depending on a GitHub release asset shape.
- mopidy builds green, and its plugin versions are pinned and Renovate-trackable.
- exchanger builds green against a refreshed lockfile.
- A cargo-binstall version bump needs no manual hash edit and cannot fail `sha256sum -c`.
- Renovate still tracks every version it tracked before (no coverage lost).
- Integrity preserved: nothing downgrades to an unverified download.

### Nice to have
- A CHANGELOG entry per touched image.
- The esrap trap recorded in `CLAUDE.md` so the next `?:` in a `.svelte` file is expected.

## Verification

Docker is not available on the dev host, so **CI is the verification surface** for the four
Dockerfile/image changes. The exchanger fix is verified locally (build green with the
refreshed lockfile + esrap override).

## Success Criteria

- `Build base (mopidy)`, `Build stack (koolna-node)`, `Build stack (koolna-dev)` and
  `Build base (exchanger)` are green on a PR that carries all four fixes.
- The open Renovate PRs can go green and merge.
- `grep -rn CARGO_BINSTALL_SHA256 base/` returns nothing.
- A subsequent pnpm or cargo-binstall bump PR builds green with no hand edit.
