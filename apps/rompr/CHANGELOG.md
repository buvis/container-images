# Changelog — rompr

## [Unreleased]

### Security

- **rompr**: the release download verifies the TLS certificate

### Changed

- **rompr**: the container runs as user kah (uid 568), not root; a volume at or below /app written by an older image is owned by www-data (uid 33): back it up and change its owner to 568 before the upgrade (`chown -R 568:568 <volume path>`); to go back to an older image, run `chown -R 33:33 <volume path>`

### Fixed

- **rompr**: PHP requests no longer depend on the PHP version in the socket path

## 2026-01-08

### Fixed

- paths must be relative to build action context
