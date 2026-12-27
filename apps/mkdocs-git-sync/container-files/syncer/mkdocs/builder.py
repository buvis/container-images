import logging
import subprocess
from pathlib import Path

logger = logging.getLogger(__name__)


class MkDocsBuilder:
    """Handles MkDocs build operations with proper error logging."""

    def __init__(self, config_path: str = "/app/config/mkdocs.yml"):
        self.config_path = Path(config_path)
        if not self.config_path.exists():
            raise FileNotFoundError(f"MkDocs config not found at {config_path}")

    def build(self) -> None:
        """Run mkdocs build. Raises CalledProcessError when it fails."""
        cmd = ["mkdocs", "build", "-f", str(self.config_path)]
        logger.info("Building documentation with MkDocs")

        # MkDocs writes straight to the container log. Do not pipe its output: a full
        # pipe that nobody reads stops the build for ever.
        subprocess.run(cmd, check=True)
