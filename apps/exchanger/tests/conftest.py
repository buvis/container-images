import os
import tempfile
from typing import Generator

import pytest

from app.config import Settings
from app.database import SQLiteDatabase
from app.utils.retry import _shutdown_event


@pytest.fixture(autouse=True)
def clear_shutdown_event() -> Generator[None, None, None]:
    # App shutdown sets this process-wide event and nothing in the app clears it.
    _shutdown_event.clear()
    yield
    _shutdown_event.clear()


class MockFcsApi:
    def __init__(self, key: str):
        self.key = key

    def request(self, endpoint: str, params: dict) -> dict | None:
        return {"code": 200, "response": []}


@pytest.fixture
def mock_fcs_api(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr("app.sources.fcs.FcsApi", MockFcsApi)


@pytest.fixture
def temp_db() -> Generator[SQLiteDatabase, None, None]:
    with tempfile.NamedTemporaryFile(suffix=".db", delete=False) as f:
        db_path = f.name
    db = SQLiteDatabase(db_path)
    yield db
    db.close()
    os.unlink(db_path)


@pytest.fixture
def settings(temp_db: SQLiteDatabase, tmp_path: str) -> Settings:
    return Settings(
        provider_api_keys={"fcs": "test-key"},
        db_path=":memory:",
        backup_dir=str(tmp_path / "backups"),
        symbols={"fcs": ["EURUSD", "BTCUSD"]},
        auto_backfill_times=("00:30",),
        auto_backfill_days=7,
        scheduler_tick_seconds=0.1,
        rate_limit_wait=1,
    )
