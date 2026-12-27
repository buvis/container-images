"""The builder runs a real child process here: the rules are about its streams."""

import os
import subprocess
import sys
from pathlib import Path

import pytest

SYNCER_DIR = Path(__file__).resolve().parent.parent


def _run_builder(tmp_path, mkdocs_script, log_level="INFO"):
    """Build with a fake mkdocs command, in a process that a timeout can stop."""
    fake = tmp_path / "bin" / "mkdocs"
    fake.parent.mkdir()
    fake.write_text(f"#!{sys.executable}\n{mkdocs_script}")
    fake.chmod(0o755)
    config = tmp_path / "mkdocs.yml"
    config.write_text("site_name: test\n")
    runner = (
        "import logging, sys\n"
        f"logging.basicConfig(level={log_level!r})\n"
        "from mkdocs.builder import MkDocsBuilder\n"
        "MkDocsBuilder(sys.argv[1]).build()\n"
    )
    return subprocess.run(
        [sys.executable, "-c", runner, str(config)],
        cwd=SYNCER_DIR,
        env={**os.environ, "PATH": f"{fake.parent}{os.pathsep}{os.environ['PATH']}"},
        capture_output=True,
        text=True,
        timeout=20,
    )


@pytest.mark.parametrize("stream", ["stdout", "stderr"])
def test_large_output_on_either_stream_does_not_stall_the_build(tmp_path, stream):
    result = _run_builder(
        tmp_path,
        f"import sys\nsys.{stream}.write('x' * 1024 * 1024 + 'END')\n",
    )

    assert result.returncode == 0
    assert getattr(result, stream).count("x" * 1024 * 1024 + "END") == 1


def test_mkdocs_warnings_stay_visible_when_only_warnings_are_logged(tmp_path):
    result = _run_builder(
        tmp_path,
        "import sys\nsys.stderr.write('WARNING - Doc file not found')\n",
        log_level="WARNING",
    )

    assert result.returncode == 0
    assert "Doc file not found" in result.stderr


def test_failed_build_raises_with_the_exit_code(tmp_path):
    result = _run_builder(
        tmp_path,
        "import sys\nsys.stderr.write('ERROR - Config error')\nsys.exit(3)\n",
    )

    assert "ERROR - Config error" in result.stderr
    assert "CalledProcessError" in result.stderr
    assert "exit status 3" in result.stderr
