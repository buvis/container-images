## 4: Rewrite README and add ARCHITECTURE.md

- "clara is feature-frozen since April 2026" comes from the PRD alone; nothing in the searched files confirms it.
- "exchanger is for use inside the cluster only" follows the PRD. The code's own rule is narrower: no Ingress unless `EXCHANGER_API_TOKEN` is set or an auth layer is in front.
- The old README link list is replaced by the table; its intro line stays.
- The purposes for mopidy, rompr, snapserver, tqm and vifm rest on Dockerfiles and README openings.
