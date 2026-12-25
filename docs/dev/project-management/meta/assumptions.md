# Assumption ledger

## 1: Add podInputHash helper and annotation key (PRD 00034)

- Tess: `spec.images` overrides do not affect the hash; the resolved `images` argument carries them.
- Ivan: the hashed struct's JSON keys are its Go field names; renaming one later changes every stored hash.
