# Split note: 00044-packaging-hygiene-and-reproducibility-v1.md
planned=12 prd_tasks=9 expansion=1.33 reasons=module_drift

## . (UNLISTED)

- 2 Digest-pin debian-slim through base/debian-slim/DIGEST: renovate.json
- 12 CHANGELOG entries and CLAUDE.md guardrail update: CLAUDE.md

## tests/shell (UNLISTED)

- 2 Digest-pin debian-slim through base/debian-slim/DIGEST: tests/shell/build_image_action.bats, tests/shell/README.md

## .github (listed)

- 1 Add debian-slim edge to dep-map: .github/dep-map.json

## .github/actions/build-image (listed)

- 2 Digest-pin debian-slim through base/debian-slim/DIGEST: .github/actions/build-image/action.yaml

## .github/workflows (listed)

- 3 Add kube-exec compile gate to shell-tests: .github/workflows/test.yaml

## apps/kube-exec (listed)

- 10 kube-exec: exec, SIGTERM handler, non-root user: apps/kube-exec/entrypoint.sh, apps/kube-exec/Dockerfile, apps/kube-exec/scripts/kube_exec.py
- 12 CHANGELOG entries and CLAUDE.md guardrail update: apps/kube-exec/CHANGELOG.md

## apps/mopidy (listed)

- 4 Pin yt-dlp and drop youtube-dl in mopidy requirements: apps/mopidy/requirements.txt
- 5 Pin apt mopidy in the Dockerfile: apps/mopidy/Dockerfile
- 6 Delete the dead GStreamer patch: apps/mopidy/patches/fix-gstreamer-structurewrapper.py, apps/mopidy/Dockerfile, apps/mopidy/requirements.txt
- 8 exec mopidy in its entrypoint: apps/mopidy/entrypoint.sh
- 11 Add Iris HTTP check to mopidy goss: apps/mopidy/goss.yaml
- 12 CHANGELOG entries and CLAUDE.md guardrail update: apps/mopidy/CHANGELOG.md

## apps/vifm (listed)

- 7 Repair vifm && chain: apps/vifm/Dockerfile
- 9 exec vifm in its entrypoint: apps/vifm/entrypoint.sh
- 12 CHANGELOG entries and CLAUDE.md guardrail update: apps/vifm/CHANGELOG.md

## base/debian-slim (listed)

- 2 Digest-pin debian-slim through base/debian-slim/DIGEST: base/debian-slim/DIGEST, base/debian-slim/Dockerfile, base/debian-slim/README.md
- 12 CHANGELOG entries and CLAUDE.md guardrail update: base/debian-slim/CHANGELOG.md
