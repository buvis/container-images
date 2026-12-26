## 2: Add release notes guard script

- A dated heading is any line matching `^## [0-9]`; the stderr line is exactly `no dated section in <file>`.
- A missing file fails through awk; an unreadable file has no separate test.

## 3: Release step skips and reports containers with empty notes

- `::error::` and `Releases skipped:` lines go to stdout.
- The release step tests use `apps/` containers only, not `base/`.
