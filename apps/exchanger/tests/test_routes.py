import gc
import gzip
import json
import os
import tempfile
import time
from datetime import date
from fnmatch import fnmatch
from pathlib import Path
from typing import Generator

import pytest
from fastapi.testclient import TestClient

from app.config import Settings
from app.database import SQLiteDatabase
from app.main import create_app
from app.models import Symbol


@pytest.fixture
def test_settings() -> Generator[Settings, None, None]:
    with tempfile.NamedTemporaryFile(suffix=".db", delete=False) as f:
        db_path = f.name

    backup_dir = tempfile.mkdtemp()

    settings = Settings(
        provider_api_keys={"fcs": "test-key"},
        db_path=db_path,
        backup_dir=backup_dir,
        symbols={},  # Empty to prevent startup backfill
        auto_backfill_times=("23:59",),
        auto_backfill_days=1,
        scheduler_tick_seconds=10,
        rate_limit_wait=0,
    )
    yield settings
    os.unlink(db_path)
    import shutil
    shutil.rmtree(backup_dir, ignore_errors=True)


class MockFcsApi:
    def __init__(self, key: str):
        pass

    def request(self, endpoint: str, params: dict) -> dict | None:
        return {"code": 200, "response": []}


@pytest.fixture
def client(test_settings: Settings, monkeypatch: pytest.MonkeyPatch) -> Generator[TestClient, None, None]:
    monkeypatch.setattr("app.sources.fcs.FcsApi", MockFcsApi)

    app = create_app(test_settings)
    with TestClient(app, raise_server_exceptions=False) as c:
        yield c


def _inject_backup_fault(
    monkeypatch: pytest.MonkeyPatch, fault: str, error: type[Exception], backup_dir: Path
) -> list[set[str]]:
    """Break one step of the backup write; record the dir listing at that moment."""
    # A handle left open by an earlier case must not be finalized into this fault
    gc.collect()
    seen: list[set[str]] = []
    real_write = gzip.GzipFile.write
    real_close = gzip.GzipFile.close

    def fail() -> None:
        seen.append({path.name for path in backup_dir.iterdir()})
        raise error("interrupted")

    def dump(obj, fp, **kwargs) -> None:
        fp.write('{"rates": [')
        fail()

    def write(self: gzip.GzipFile, data) -> int:
        real_write(self, bytes(data)[: len(data) // 2])
        fail()

    def close(self: gzip.GzipFile) -> None:
        was_open = self.fileobj is not None
        real_close(self)
        if was_open:
            fail()

    def publish(src, dst, **kwargs) -> None:
        fail()

    if fault == "serialize":
        monkeypatch.setattr(json, "dump", dump)
    elif fault == "gzip_write":
        monkeypatch.setattr(gzip.GzipFile, "write", write)
    elif fault == "gzip_close":
        monkeypatch.setattr(gzip.GzipFile, "close", close)
    else:
        monkeypatch.setattr(os, "replace", publish)
        monkeypatch.setattr(os, "rename", publish)
    return seen


class TestHealthEndpoint:
    def test_health(self, client: TestClient) -> None:
        response = client.get("/api/health")
        assert response.status_code == 200
        assert response.json() == {"status": "ok"}


class TestProvidersEndpoint:
    def test_list_providers(self, client: TestClient) -> None:
        response = client.get("/api/providers")
        assert response.status_code == 200
        providers = response.json()
        assert "fcs" in providers
        assert "cnb" in providers


class TestProvidersStatusEndpoint:
    def test_providers_status(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.commit()
        db.close()

        response = client.get("/api/providers/status")
        assert response.status_code == 200
        data = response.json()
        assert isinstance(data, list)
        status_by_name = {item["name"]: item for item in data}
        assert status_by_name["fcs"]["symbol_count"] == 1
        assert status_by_name["fcs"]["healthy"] is True
        assert status_by_name["cnb"]["symbol_count"] == 0
        assert status_by_name["cnb"]["healthy"] is False


class TestRatesEndpoint:
    def test_get_rate_not_found(self, client: TestClient) -> None:
        response = client.get("/api/rates", params={"date": "2024-01-01", "symbol": "EURUSD", "provider": "fcs"})
        assert response.status_code == 200
        assert response.json() == {"rate": None, "provider": None}

    def test_get_rate_found(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.commit()
        db.upsert_rate("2024-01-15", "EURUSD", "fcs", 1.0850)
        db.commit()
        db.close()

        response = client.get("/api/rates", params={"date": "2024-01-15", "symbol": "EURUSD", "provider": "fcs"})
        assert response.status_code == 200
        assert response.json() == {"rate": 1.0850, "provider": None}

    def test_get_rate_missing_provider(self, client: TestClient) -> None:
        response = client.get("/api/rates", params={"date": "2024-01-01", "symbol": "EURUSD"})
        assert response.status_code == 422


class TestRatesListEndpoint:
    def test_list_rates_for_date(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.commit()
        db.upsert_rate("2024-01-15", "EURUSD", "fcs", 1.0850)
        db.commit()
        db.close()

        response = client.get("/api/rates/list", params={"date": "2024-01-15", "provider": "fcs"})
        assert response.status_code == 200
        assert response.json() == [
            {"symbol": "EURUSD", "rate": 1.0850, "provider": "fcs", "type": "forex", "provider_symbol": "EURUSD"}
        ]


class TestBackfillEndpoint:
    def test_backfill_starts(self, client: TestClient) -> None:
        response = client.post("/api/backfill", params={"provider": "fcs", "length": 5})
        assert response.status_code == 200
        data = response.json()
        assert data["scheduled"] is True

    def test_backfill_custom_symbols(self, client: TestClient) -> None:
        response = client.post("/api/backfill", params={"provider": "fcs", "length": 5, "symbols": "GBPUSD,JPYUSD"})
        assert response.status_code == 200
        assert response.json()["scheduled"] is True

    def test_backfill_all_providers(self, client: TestClient) -> None:
        response = client.post("/api/backfill", params={"provider": "all", "length": 5})
        assert response.status_code == 200
        assert response.json()["scheduled"] is True

    def test_backfill_missing_provider(self, client: TestClient) -> None:
        response = client.post("/api/backfill", params={"length": 5})
        assert response.status_code == 422


class TestPopulateSymbolsEndpoint:
    def test_populate_starts(self, client: TestClient) -> None:
        response = client.post("/api/populate_symbols", params={"provider": "fcs"})
        assert response.status_code == 200
        data = response.json()
        assert data["scheduled"] is True

    def test_populate_all_providers(self, client: TestClient) -> None:
        response = client.post("/api/populate_symbols", params={"provider": "all"})
        assert response.status_code == 200
        assert response.json()["scheduled"] is True

    def test_populate_missing_provider(self, client: TestClient) -> None:
        response = client.post("/api/populate_symbols")
        assert response.status_code == 422


class TestTaskStatusEndpoint:
    def test_task_status_empty(self, client: TestClient) -> None:
        time.sleep(0.5)
        response = client.get("/api/task_status")
        assert response.status_code == 200
        assert isinstance(response.json(), dict)


class TestSymbolListEndpoints:
    def test_forex_list_empty(self, client: TestClient) -> None:
        response = client.get("/api/forex/list")
        assert response.status_code == 200
        assert response.json() == []

    def test_crypto_list_empty(self, client: TestClient) -> None:
        response = client.get("/api/crypto/list")
        assert response.status_code == 200
        assert response.json() == []

    def test_forex_list_with_data(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.commit()
        db.close()

        response = client.get("/api/forex/list")
        assert response.status_code == 200
        data = response.json()
        assert len(data) == 1
        assert data[0]["symbol"] == "EURUSD"
        assert data[0]["provider"] == "fcs"

    def test_forex_list_with_query(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [
            Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro"),
            Symbol(provider="fcs", symbol="GBPUSD", provider_symbol="GBPUSD", type="forex", name="Pound"),
        ])
        db.commit()
        db.close()

        response = client.get("/api/forex/list", params={"q": "EUR"})
        assert response.status_code == 200
        data = response.json()
        assert len(data) == 1
        assert data[0]["symbol"] == "EURUSD"

    def test_symbols_list_by_provider(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="FCS Euro")])
        db.populate_symbols("cnb", [Symbol(provider="cnb", symbol="EURCZK", provider_symbol="EURCZK", type="forex", name="CNB Euro")])
        db.commit()
        db.close()

        response = client.get("/api/symbols/list", params={"provider": "cnb"})
        assert response.status_code == 200
        data = response.json()
        assert len(data) == 1
        assert data[0]["provider"] == "cnb"


class TestBackupRestoreEndpoints:
    def test_backup_creates_file(self, client: TestClient, test_settings: Settings) -> None:
        time.sleep(0.5)
        response = client.post("/api/backup")
        assert response.status_code == 200
        data = response.json()
        assert "filename" in data
        assert "timestamp" in data
        assert data["rates_count"] == 0
        assert data["symbols_count"] == 0

        # Verify file was created
        from pathlib import Path
        backup_path = Path(test_settings.backup_dir) / data["filename"]
        assert backup_path.exists()

    def test_backup_with_data(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.commit()
        db.upsert_rate("2024-01-15", "EURUSD", "fcs", 1.0850)
        db.commit()
        db.close()

        time.sleep(0.5)
        response = client.post("/api/backup")
        assert response.status_code == 200
        data = response.json()
        assert data["rates_count"] == 1
        assert data["symbols_count"] == 1

        # Verify file contents
        import gzip
        import json
        from pathlib import Path
        backup_path = Path(test_settings.backup_dir) / data["filename"]
        with gzip.open(backup_path, "rt", encoding="utf-8") as f:
            backup_data = json.load(f)
        assert len(backup_data["rates"]) == 1
        assert backup_data["rates"][0]["provider"] == "fcs"

    def test_list_backups(self, client: TestClient) -> None:
        time.sleep(0.5)
        # Create a backup first
        client.post("/api/backup")

        response = client.get("/api/backups")
        assert response.status_code == 200
        backups = response.json()
        assert len(backups) >= 1
        assert "filename" in backups[0]
        assert "timestamp" in backups[0]

    def test_restore(self, client: TestClient, test_settings: Settings) -> None:
        # Add data and create backup
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.commit()
        db.upsert_rate("2024-01-15", "EURUSD", "fcs", 1.0850)
        db.commit()
        db.close()

        time.sleep(0.5)
        backup_response = client.post("/api/backup")
        timestamp = backup_response.json()["timestamp"]

        # Clear and restore
        response = client.post("/api/restore", params={"timestamp": timestamp})
        assert response.status_code == 200
        data = response.json()
        assert data["timestamp"] == timestamp
        assert data["rates"] == 1
        assert data["symbols"] == 1

    def test_restore_not_found(self, client: TestClient) -> None:
        time.sleep(0.5)
        response = client.post("/api/restore", params={"timestamp": "19700101_000000"})
        assert response.status_code == 404

    def test_restore_invalid_timestamp(self, client: TestClient) -> None:
        time.sleep(0.5)
        response = client.post("/api/restore", params={"timestamp": "invalid"})
        assert response.status_code == 400

    def test_restore_path_traversal_attempt(self, client: TestClient) -> None:
        time.sleep(0.5)
        response = client.post("/api/restore", params={"timestamp": "../../../etc/passwd"})
        assert response.status_code == 400

    def test_backup_keeps_newest_30_and_leaves_foreign_names(
        self, client: TestClient, test_settings: Settings
    ) -> None:
        from pathlib import Path
        backup_dir = Path(test_settings.backup_dir)
        older = [f"backup_202001{day:02d}_000000.json.gz" for day in range(1, 31)]
        # Both foreign names would be pruned or counted by a looser match
        foreign = ["backup_x.json.gz", "backup_20190101_000000_copy.json.gz"]
        # Newest name written first, so file age on disk disagrees with name order
        for name in [*reversed(older), *foreign]:
            (backup_dir / name).write_bytes(b"old")

        time.sleep(0.5)
        response = client.post("/api/backup")
        assert response.status_code == 200

        remaining = {path.name for path in backup_dir.iterdir()}
        assert remaining == {response.json()["filename"], *older[1:], *foreign}

    def test_backup_prunes_nothing_when_total_is_30(
        self, client: TestClient, test_settings: Settings
    ) -> None:
        from pathlib import Path
        backup_dir = Path(test_settings.backup_dir)
        older = [f"backup_202103{day:02d}_120000.json.gz" for day in range(1, 30)]
        for name in older:
            (backup_dir / name).write_bytes(b"old")

        time.sleep(0.5)
        response = client.post("/api/backup")
        assert response.status_code == 200

        remaining = {path.name for path in backup_dir.iterdir()}
        assert remaining == {response.json()["filename"], *older}

    @pytest.mark.parametrize("existing_count", [0, 35], ids=["empty_dir", "over_30_backups"])
    @pytest.mark.parametrize(
        ("fault", "error"),
        [
            ("serialize", OSError),
            ("serialize", ValueError),
            ("gzip_write", OSError),
            ("gzip_close", OSError),
            ("publish", OSError),
        ],
    )
    def test_interrupted_backup_leaves_backup_dir_untouched(
        self,
        client: TestClient,
        test_settings: Settings,
        monkeypatch: pytest.MonkeyPatch,
        fault: str,
        error: type[Exception],
        existing_count: int,
    ) -> None:
        backup_dir = Path(test_settings.backup_dir)
        existing = {
            f"backup_2020{1 + i // 28:02d}{1 + i % 28:02d}_000000.json.gz"
            for i in range(existing_count)
        }
        # Files this request did not create must survive its cleanup
        existing |= {"backup_x.json.gz", "notes.tmp"}
        for name in existing:
            (backup_dir / name).write_bytes(b"old")
        seen_at_fault =_inject_backup_fault(monkeypatch, fault, error, backup_dir)

        response = client.post("/api/backup")

        assert response.status_code == 500
        assert {path.name for path in backup_dir.iterdir()} == existing
        assert all((backup_dir / name).read_bytes() == b"old" for name in existing)
        # Mid-write the only new file is a temporary one that is not a backup name
        temporary = seen_at_fault[0] - existing
        assert len(temporary) == 1
        assert not fnmatch(temporary.pop(), "backup_*.json.gz")

    def test_successful_backup_adds_only_one_readable_backup_file(
        self, client: TestClient, test_settings: Settings
    ) -> None:
        backup_dir = Path(test_settings.backup_dir)
        existing = {"backup_20200101_000000.json.gz", "notes.tmp"}
        for name in existing:
            (backup_dir / name).write_bytes(b"old")
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.populate_symbols("cnb", [Symbol(provider="cnb", symbol="EURCZK", provider_symbol="EURCZK", type="forex", name="Euro CZK")])
        db.commit()
        db.upsert_rate("2024-01-15", "EURUSD", "fcs", 1.0850)
        db.upsert_rate("2024-01-15", "EURCZK", "cnb", 25.5)
        db.commit()
        db.close()

        response = client.post("/api/backup")

        assert response.status_code == 200
        filename = response.json()["filename"]
        assert filename == f"backup_{response.json()['timestamp']}.json.gz"
        assert {path.name for path in backup_dir.iterdir()} == existing | {filename}
        with gzip.open(backup_dir / filename, "rt", encoding="utf-8") as f:
            rates = json.load(f)["rates"]
        assert sorted(rate["provider"] for rate in rates) == ["cnb", "fcs"]

    def test_restore_into_empty_database_recovers_symbols_rates_and_favorites(
        self, client: TestClient, test_settings: Settings, tmp_path
    ) -> None:
        import shutil
        from dataclasses import replace
        from pathlib import Path
        self._seed_recovery_data(client, test_settings)
        original = self._snapshot(client)

        time.sleep(0.5)
        backup = client.post("/api/backup").json()

        # A lost volume: new database, only the backup file is copied over
        (tmp_path / "backups").mkdir()
        shutil.copy(Path(test_settings.backup_dir) / backup["filename"], tmp_path / "backups")
        settings = replace(
            test_settings, db_path=str(tmp_path / "fresh.db"), backup_dir=str(tmp_path / "backups")
        )
        with TestClient(create_app(settings), raise_server_exceptions=False) as fresh:
            time.sleep(0.5)
            assert all(not items for items in self._snapshot(fresh).values())

            response = fresh.post("/api/restore", params={"timestamp": backup["timestamp"]})
            assert response.status_code == 200
            assert self._snapshot(fresh) == original

    def _seed_recovery_data(self, client: TestClient, settings: Settings) -> None:
        db = SQLiteDatabase(settings.db_path)
        db.populate_symbols("fcs", [
            Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro"),
            Symbol(provider="fcs", symbol="GBPUSD", provider_symbol="GBPUSD", type="forex", name="Pound"),
        ])
        db.populate_symbols("cnb", [
            Symbol(provider="cnb", symbol="EURCZK", provider_symbol="EUR", type="forex", name="Euro CZK"),
        ])
        db.commit()
        db.upsert_rate("2024-01-15", "EURUSD", "fcs", 1.0850)
        db.upsert_rate("2024-01-16", "EURUSD", "fcs", 1.0860)
        db.upsert_rate("2024-01-15", "EURCZK", "cnb", 25.5)
        db.commit()
        db.close()

        for provider, provider_symbol in (("fcs", "GBPUSD"), ("cnb", "EUR")):
            response = client.post(
                "/api/favorites", json={"provider": provider, "provider_symbol": provider_symbol}
            )
            assert response.status_code == 200

    def _snapshot(self, client: TestClient) -> dict[str, list]:
        symbols = [
            item
            for provider in ("fcs", "cnb")
            for item in client.get("/api/symbols/list", params={"provider": provider}).json()
        ]
        rates = [
            {"date": day, **item}
            for day in ("2024-01-15", "2024-01-16")
            for provider in ("fcs", "cnb")
            for item in client.get("/api/rates/list", params={"date": day, "provider": provider}).json()
        ]
        favorites = [
            (item["provider"], item["provider_symbol"])
            for item in client.get("/api/favorites").json()
        ]
        return {
            "symbols": sorted(symbols, key=lambda s: (s["provider"], s["symbol"])),
            "rates": sorted(rates, key=lambda r: (r["date"], r["provider"], r["symbol"])),
            "favorites": sorted(favorites),
        }


class TestRatesHistoryEndpoint:
    def test_rates_history_empty(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.commit()
        db.close()

        response = client.get("/api/rates/history", params={
            "symbol": "EURUSD",
            "from_date": "2024-01-01",
            "to_date": "2024-01-05"
        })
        assert response.status_code == 200
        data = response.json()
        assert len(data) == 5
        assert all(item["rate"] is None for item in data)

    def test_rates_history_with_data(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.commit()
        db.upsert_rate("2024-01-02", "EURUSD", "fcs", 1.0850)
        db.upsert_rate("2024-01-03", "EURUSD", "fcs", 1.0860)
        db.commit()
        db.close()

        response = client.get("/api/rates/history", params={
            "symbol": "EURUSD",
            "from_date": "2024-01-01",
            "to_date": "2024-01-05"
        })
        assert response.status_code == 200
        data = response.json()
        assert len(data) == 5
        rates_by_date = {item["date"]: item["rate"] for item in data}
        assert rates_by_date["2024-01-01"] is None
        assert rates_by_date["2024-01-02"] == 1.0850
        assert rates_by_date["2024-01-03"] == 1.0860

    def test_rates_history_invalid_date_range(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.commit()
        db.close()

        response = client.get("/api/rates/history", params={
            "symbol": "EURUSD",
            "from_date": "2024-01-10",
            "to_date": "2024-01-01"
        })
        assert response.status_code == 400


class TestRatesCoverageEndpoint:
    def test_coverage_empty(self, client: TestClient) -> None:
        response = client.get("/api/rates/coverage", params={"year": 2024})
        assert response.status_code == 200
        assert response.json() == {}

    def test_coverage_with_data(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.commit()
        db.upsert_rate("2024-01-15", "EURUSD", "fcs", 1.0850)
        db.upsert_rate("2024-01-16", "EURUSD", "fcs", 1.0860)
        db.upsert_rate("2024-02-01", "EURUSD", "fcs", 1.0870)
        db.commit()
        db.close()

        response = client.get("/api/rates/coverage", params={"year": 2024})
        assert response.status_code == 200
        data = response.json()
        assert data["2024-01-15"] == 1
        assert data["2024-01-16"] == 1
        assert data["2024-02-01"] == 1

    def test_coverage_with_provider_filter(self, client: TestClient, test_settings: Settings) -> None:
        db = SQLiteDatabase(test_settings.db_path)
        db.populate_symbols("fcs", [Symbol(provider="fcs", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")])
        db.populate_symbols("cnb", [Symbol(provider="cnb", symbol="EURCZK", provider_symbol="EURCZK", type="forex", name="Euro CZK")])
        db.commit()
        db.upsert_rate("2024-01-15", "EURUSD", "fcs", 1.0850)
        db.upsert_rate("2024-01-15", "EURCZK", "cnb", 25.5)
        db.commit()
        db.close()

        response = client.get("/api/rates/coverage", params={"year": 2024, "provider": "cnb"})
        assert response.status_code == 200
        data = response.json()
        assert data["2024-01-15"] == 1
        assert "2024-01-16" not in data


class TestFavoritesEndpoints:
    @pytest.fixture(autouse=True)
    def setup_symbols(self, test_settings: Settings) -> None:
        """Create test symbols needed for favorites tests."""
        db = SQLiteDatabase(test_settings.db_path)
        db.upsert_symbols("cnb", [
            Symbol(provider="cnb", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro/USD"),
            Symbol(provider="cnb", symbol="JPYUSD", provider_symbol="JPYUSD", type="forex", name="Yen/USD"),
        ])
        db.upsert_symbols("fcs", [
            Symbol(provider="fcs", symbol="GBPUSD", provider_symbol="GBPUSD", type="forex", name="Pound/USD"),
        ])
        db.commit()
        db.close()

    def test_favorites_empty(self, client: TestClient) -> None:
        response = client.get("/api/favorites")
        assert response.status_code == 200
        assert response.json() == []

    def test_add_and_list_favorite(self, client: TestClient) -> None:
        response = client.post("/api/favorites", json={"provider": "cnb", "provider_symbol": "EURUSD"})
        assert response.status_code == 200
        assert response.json() == {"provider": "cnb", "provider_symbol": "EURUSD"}

        response = client.get("/api/favorites")
        assert response.status_code == 200
        favorites = response.json()
        assert any(f["provider"] == "cnb" and f["provider_symbol"] == "EURUSD" for f in favorites)

    def test_add_favorite_symbol_not_found(self, client: TestClient) -> None:
        response = client.post("/api/favorites", json={"provider": "cnb", "provider_symbol": "NOTEXIST"})
        assert response.status_code == 404

    def test_delete_favorite(self, client: TestClient) -> None:
        client.post("/api/favorites", json={"provider": "fcs", "provider_symbol": "GBPUSD"})

        response = client.delete("/api/favorites/fcs/GBPUSD")
        assert response.status_code == 200
        assert response.json() == {"provider": "fcs", "provider_symbol": "GBPUSD"}

        response = client.get("/api/favorites")
        assert response.status_code == 200
        favorites = response.json()
        assert not any(f["provider"] == "fcs" and f["provider_symbol"] == "GBPUSD" for f in favorites)

    def test_add_duplicate_favorite(self, client: TestClient) -> None:
        client.post("/api/favorites", json={"provider": "cnb", "provider_symbol": "JPYUSD"})
        response = client.post("/api/favorites", json={"provider": "cnb", "provider_symbol": "JPYUSD"})
        assert response.status_code == 200

        response = client.get("/api/favorites")
        favorites = response.json()
        matches = [f for f in favorites if f["provider"] == "cnb" and f["provider_symbol"] == "JPYUSD"]
        assert len(matches) == 1
