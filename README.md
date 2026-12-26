My container images:

| Image | Kind | Purpose |
| --- | --- | --- |
| [clara](./apps/clara) | app | Personal relationship manager with a web UI |
| [debian-slim](./base/debian-slim) | base | Debian base for mopidy, rompr, snapserver and vifm |
| [exchanger](./apps/exchanger) | app | Caching proxy for exchange rates |
| [koolna-base](./base/koolna-base) | base | Base for Koolna dev environments: git, mise, kubectl and shells |
| [koolna-dev](./base/koolna-dev) | base | koolna-base with Node, Python, Rust and personal CLI tools |
| [koolna-git-clone](./apps/koolna-git-clone) | app | Init container that clones the workspace and installs the bootstrap script |
| [koolna-node](./base/koolna-node) | base | koolna-base with Node, pnpm and Deno |
| [koolna-operator](./apps/koolna-operator) | app | Kubernetes operator for Koolna dev environments |
| [koolna-python](./base/koolna-python) | base | koolna-base with Python, uv, Ruff and Poetry |
| [koolna-rust](./base/koolna-rust) | base | koolna-base with Rust and build tools |
| [koolna-session-manager](./apps/koolna-session-manager) | app | Koolna sidecar for tmux, SSH and credential sync |
| [koolna-webui](./apps/koolna-webui) | app | Web UI to manage Koolna environments and open terminals |
| [kube-exec](./apps/kube-exec) | app | Runs a command or script in a chosen Kubernetes pod |
| [mkdocs-git-sync](./apps/mkdocs-git-sync) | app | Builds a MkDocs site and keeps it in sync with a git repo |
| [mopidy](./apps/mopidy) | app | Mopidy music server |
| [rompr](./apps/rompr) | app | RompR web music player |
| [snapserver](./apps/snapserver) | app | Snapcast server |
| [tqm](./apps/tqm) | app | The tqm command line tool from autobrr |
| [vifm](./apps/vifm) | app | Vifm file manager |

See [ARCHITECTURE.md](./ARCHITECTURE.md) for how the Koolna parts fit together.
