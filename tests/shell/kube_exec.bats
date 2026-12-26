#!/usr/bin/env bats

bats_require_minimum_version 1.5.0

load lib/common

setup() {
  app="$REPO_ROOT/apps/kube-exec"
  cd "$BATS_TEST_TMPDIR"
  write_kubernetes_stubs
  write_runner
}

# Stub kubernetes package. BLOCK_AT (load, list or exec) picks the call that
# writes the "ready" marker and then blocks. Calls are logged to "calls".
write_kubernetes_stubs() {
  mkdir -p stubs/kubernetes
  : > stubs/kubernetes/__init__.py
  cat > stubs/kubernetes/fake.py <<'PY'
import os
import time


def record(*fields):
    with open(os.environ["CALLS"], "a") as log:
        log.write(" ".join(fields) + "\n")


def block_if(point):
    if os.environ.get("BLOCK_AT") == point:
        open(os.environ["READY"], "w").close()
        time.sleep(30)
PY
  cat > stubs/kubernetes/config.py <<'PY'
from kubernetes import fake


def load_incluster_config():
    fake.block_if("load")
PY
  cat > stubs/kubernetes/client.py <<'PY'
from types import SimpleNamespace as NS

from kubernetes import fake


class CoreV1Api:
    def list_namespaced_pod(self, namespace, label_selector):
        fake.record("list", namespace, label_selector)
        fake.block_if("list")
        return NS(items=[NS(metadata=NS(name=n)) for n in ("pod-a", "pod-b")])

    def connect_get_namespaced_pod_exec(self):
        pass
PY
  cat > stubs/kubernetes/stream.py <<'PY'
from kubernetes import fake


class Response:
    def __init__(self, name):
        self.name = name
        self.open = True

    def is_open(self):
        return self.open

    def update(self, timeout):
        fake.block_if("exec")
        self.open = False

    def peek_stdout(self):
        return True

    def read_stdout(self):
        return "out from " + self.name

    def peek_stderr(self):
        return False


def stream(func, name, namespace, command, **kwargs):
    fake.record("exec", name, namespace, *command)
    return Response(name)
PY
}

# Prints the script's Popen returncode: 143 for a handled exit, -15 for death by
# signal. Argument "term" sends SIGTERM once the stubbed call is blocking.
write_runner() {
  cat > runner.py <<'PY'
import os
import signal
import subprocess
import sys
import time

child = subprocess.Popen(
    [sys.executable, sys.argv[1]],
    stdout=open("script.out", "w"),
    preexec_fn=lambda: signal.signal(signal.SIGTERM, signal.SIG_DFL),
)
try:
    if sys.argv[2] == "term":
        deadline = time.monotonic() + 10
        while not os.path.exists(os.environ["READY"]):
            if child.poll() is not None or time.monotonic() > deadline:
                sys.exit("script never reached the blocking call")
            time.sleep(0.05)
        child.send_signal(signal.SIGTERM)
    print(child.wait(timeout=10))
finally:
    if child.poll() is None:
        child.kill()
        child.wait()
PY
}

# $1 is "term" or "none", $2 is the stubbed call that blocks.
run_kube_exec() {
  run --separate-stderr env \
    PYTHONPATH="$BATS_TEST_TMPDIR/stubs" PYTHONDONTWRITEBYTECODE=1 \
    NAMESPACE=team-ns LABEL=app=worker COMMAND='echo hi' \
    CALLS="$BATS_TEST_TMPDIR/calls" READY="$BATS_TEST_TMPDIR/ready" \
    BLOCK_AT="$2" \
    python3 runner.py "$app/scripts/kube_exec.py" "$1"
}

@test "SIGTERM during the first cluster call exits 143 through a handler" {
  run_kube_exec term load

  [ "$status" -eq 0 ]
  [ "$output" = 143 ]
}

@test "SIGTERM while listing pods exits 143 through a handler" {
  run_kube_exec term list

  [ "$status" -eq 0 ]
  [ "$output" = 143 ]
  [ "$(cat calls)" = 'list team-ns app=worker' ]
}

@test "SIGTERM during a pod exec exits 143 and starts no further exec" {
  run_kube_exec term exec

  [ "$status" -eq 0 ]
  [ "$output" = 143 ]
  [ "$(cat calls)" = "$(printf '%s\n' 'list team-ns app=worker' \
    'exec pod-a team-ns /bin/sh -c echo hi')" ]
}

@test "without SIGTERM runs the command in every pod and exits 0" {
  run_kube_exec none never

  [ "$status" -eq 0 ]
  [ "$output" = 0 ]
  [ "$(cat script.out)" = "$(printf '%s\n' 'out from pod-a' 'out from pod-b')" ]
  [ "$(cat calls)" = "$(printf '%s\n' 'list team-ns app=worker' \
    'exec pod-a team-ns /bin/sh -c echo hi' \
    'exec pod-b team-ns /bin/sh -c echo hi')" ]
}

@test "entrypoint ends by replacing the shell with python" {
  [ "$(tail -n 1 "$app/entrypoint.sh")" = 'exec python ./kube_exec.py' ]
}

@test "Dockerfile drops to 65534:65534 right after installing requirements" {
  next_line="$(awk 'found { print; exit }
    $0 == "RUN pip install --no-cache-dir -r requirements.txt" { found = 1 }' \
    "$app/Dockerfile")"

  [ "$next_line" = 'USER 65534:65534' ]
  # No other USER instruction may override it.
  [ "$(awk '$1 == "USER"' "$app/Dockerfile")" = 'USER 65534:65534' ]
}
