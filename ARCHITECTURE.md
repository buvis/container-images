# Architecture

Koolna runs dev environments as Kubernetes pods. This file describes its parts and how they talk to each other.

## Images

The [README table](./README.md) lists every image in this repo.

## Koolna components

**operator** ([koolna-operator](./apps/koolna-operator)) watches Koolna custom resources. For each one it manages a workspace volume claim, a cache volume claim, a pod, a Service and, if you set an SSH key, a ConfigMap. The pod has the git-clone init container, a main container named koolna and a session-manager sidecar. The operator also merges credential Secrets into one shared Secret, and writes the status that the webui reads.

**webui** ([koolna-webui](./apps/koolna-webui)) is a Go API with a React front end. It talks to the Kubernetes API to create, pause, resume and delete Koolna resources, which the operator then acts on. For a browser terminal, it runs koolna-attach in the session-manager container with a Kubernetes exec.

**session-manager** ([koolna-session-manager](./apps/koolna-session-manager)) is the sidecar. It shares the process namespace with the main container and uses nsenter to run shells there. It runs the tmux session, runs sshd when you set an SSH key, and syncs credential files with Kubernetes Secrets. It reports bootstrap progress to the operator through a pod annotation.

**git-clone** ([koolna-git-clone](./apps/koolna-git-clone)) is the init container. It clones the workspace repo, sets up git credentials and copies the bootstrap script to the cache volume. The main container then runs that script.

**koolna-base** ([koolna-base](./base/koolna-base)) is a Debian image with git, mise, kubectl, Neovim and common shells. The operator runs the image that the Koolna resource names as the main container. koolna-base is one choice, and the four images below build on it.

**koolna-node** ([koolna-node](./base/koolna-node)) builds on koolna-base and adds Node, pnpm and Deno. It serves as a main container image, where the session-manager opens shells.

**koolna-python** ([koolna-python](./base/koolna-python)) builds on koolna-base and adds Python, uv, Ruff and Poetry. It serves as a main container image, where the session-manager opens shells.

**koolna-rust** ([koolna-rust](./base/koolna-rust)) builds on koolna-base and adds Rust and build tools. It serves as a main container image, where the session-manager opens shells.

**koolna-dev** ([koolna-dev](./base/koolna-dev)) builds on koolna-base and adds Node, Python, Rust and personal CLI tools. It serves as a main container image, where the session-manager opens shells.

## Bootstrap data flow

All paths that start with a slash in this section are paths inside the pod. The source of the marker names is [koolna-markers.env](./apps/koolna-git-clone/koolna-markers.env).

1. The git-clone init container clones the repo into /workspace, unless a clone is already there. It copies [bootstrap.sh](./apps/koolna-git-clone/bootstrap.sh) and the marker names file to /cache/.koolna.
2. The main container runs /cache/.koolna/bootstrap.sh as its start command. The script removes old markers and writes its process ID to /cache/.koolna/pid.
3. The script installs mise if needed, sets up dotfiles, runs the init command and installs the mise tools. It writes the current step to /cache/.koolna/phase.
4. On success the script creates /cache/.koolna/ready. On failure it writes a text that starts with "Failed:" to the phase file and creates /cache/.koolna/failed.
5. The session-manager finds the main process through the pid file. It waits for the ready or failed marker and copies each new phase into the pod annotation koolna.buvis.net/bootstrap-step.
6. After the ready marker appears, the session-manager starts the tmux session. Its readiness probe then passes.
7. The operator reads the annotation. While the pod runs but is not ready, the annotation text becomes the phase in the Koolna status. The operator also sets the Bootstrapped condition from it.
8. The webui API reads the phase from the Koolna status and returns it to the browser.

## Status notes

- clara is feature-frozen since April 2026.
- exchanger is for use inside the cluster only.
