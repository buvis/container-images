import secrets
import string
import time
from contextlib import contextmanager
from pathlib import Path
from typing import Callable, ContextManager, Iterator

import pytest
from fastapi.testclient import TestClient

from app.config import load_settings
from app.database import SQLiteDatabase
from app.main import create_app
from app.models import Symbol

TOKEN = "s3cret-token"
CONFIGURED_TOKENS = (TOKEN, "other-token", "kl\u00ed\u010d-42")
UNAUTHORIZED = {"detail": "Missing or invalid API token"}

BACKFILL = ("/api/backfill", {"provider": "fcs", "length": 5})
RESTORE_UNKNOWN = ("/api/restore", {"timestamp": "19700101_000000"})
BACKUP = ("/api/backup", {})
GATED_REQUESTS = (BACKFILL, RESTORE_UNKNOWN, BACKUP)

EURUSD_CNB = {"provider": "cnb", "provider_symbol": "EURUSD"}
CHAIN = {
    "date": "2024-01-15",
    "from_currency": "EUR",
    "intermediate": "CZK",
    "to_currency": "USD",
    "from_provider": "cnb",
    "to_provider": "cnb",
}
# (method, path, params, json). DELETE needs the favorite that the POST before it adds.
OPEN_REQUESTS = (
    ("GET", "/api/health", {}, None),
    ("GET", "/api/config", {}, None),
    ("GET", "/api/providers", {}, None),
    ("GET", "/api/providers/status", {}, None),
    ("GET", "/api/rates", {"date": "2024-01-15", "symbol": "EURUSD", "provider": "cnb"}, None),
    ("GET", "/api/rates/list", {"date": "2024-01-15", "provider": "cnb"}, None),
    ("GET", "/api/rates/history", {"symbol": "EURUSD"}, None),
    ("GET", "/api/rates/coverage", {"year": 2024}, None),
    ("GET", "/api/rates/missing", {"year": 2024, "symbols": "EURUSD"}, None),
    ("GET", "/api/rates/chain", CHAIN, None),
    ("GET", "/api/task_status", {}, None),
    ("GET", "/api/symbols/list", {}, None),
    ("GET", "/api/symbols/multi-provider", {}, None),
    ("GET", "/api/symbols/by-normalized/EURUSD", {}, None),
    ("GET", "/api/forex/list", {}, None),
    ("GET", "/api/crypto/list", {}, None),
    ("GET", "/api/backups", {}, None),
    ("POST", "/api/favorites", {}, EURUSD_CNB),
    ("GET", "/api/favorites", {}, None),
    ("DELETE", "/api/favorites/cnb/EURUSD", {}, None),
    ("POST", "/api/populate_symbols", {"provider": "all"}, None),
)

StartApp = Callable[[str | None], ContextManager[TestClient]]


class MockFcsApi:
    def __init__(self, key: str):
        self.key = key

    def request(self, endpoint: str, params: dict) -> dict | None:
        return {"code": 200, "response": []}


@pytest.fixture
def db_path(tmp_path: Path) -> str:
    return str(tmp_path / "exchanger.db")


@pytest.fixture
def backup_dir(tmp_path: Path) -> Path:
    path = tmp_path / "backups"
    path.mkdir()
    return path


@pytest.fixture
def start_app(db_path: str, backup_dir: Path, monkeypatch: pytest.MonkeyPatch) -> StartApp:
    """Start the app from its environment, as the deployment does. None leaves the token unset."""
    monkeypatch.setattr("app.sources.fcs.FcsApi", MockFcsApi)
    monkeypatch.setattr("app.sources.cnb._default_http_get", lambda url: "")  # No network
    monkeypatch.setenv("PROVIDER_FCS_API_KEY", "test-key")
    monkeypatch.setenv("DB_PATH", db_path)
    monkeypatch.setenv("BACKUP_DIR", str(backup_dir))
    monkeypatch.setenv("SYMBOLS", "")  # Empty to prevent startup backfill
    monkeypatch.setenv("AUTO_BACKFILL_TIME", "23:59")
    monkeypatch.setenv("AUTO_BACKFILL_DAYS", "1")
    monkeypatch.setenv("SCHEDULER_TICK_SECONDS", "10")
    monkeypatch.setenv("RATE_LIMIT_WAIT", "0")

    @contextmanager
    def start(token: str | None) -> Iterator[TestClient]:
        if token is None:
            monkeypatch.delenv("EXCHANGER_API_TOKEN", raising=False)
        else:
            monkeypatch.setenv("EXCHANGER_API_TOKEN", token)
        with TestClient(create_app(load_settings()), raise_server_exceptions=False) as client:
            time.sleep(0.5)
            yield client

    return start


def bearer(token: str) -> dict[str, bytes]:
    return {"Authorization": f"Bearer {token}".encode()}


def with_character_changed(token: str, index: int) -> str:
    replacement = secrets.choice([c for c in string.ascii_letters if c != token[index]])
    return token[:index] + replacement + token[index + 1:]


def assert_all_gated(client: TestClient, headers: dict[str, bytes], extra_params: dict[str, str] | None = None) -> None:
    for path, params in GATED_REQUESTS:
        response = client.post(path, params={**params, **(extra_params or {})}, headers=headers)
        assert (path, headers, response.status_code) == (path, headers, 401)
        assert response.json() == UNAUTHORIZED


def seed_rate(db_path: str, rate: float) -> None:
    db = SQLiteDatabase(db_path)
    db.upsert_symbols("cnb", [
        Symbol(provider="cnb", symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro/USD"),
    ])
    db.commit()
    db.upsert_rate("2024-01-15", "EURUSD", "cnb", rate)
    db.commit()
    db.close()


def read_rate(client: TestClient) -> float | None:
    response = client.get("/api/rates", params={"date": "2024-01-15", "symbol": "EURUSD", "provider": "cnb"})
    assert response.status_code == 200
    return response.json()["rate"]


class TestTokenSetting:
    @pytest.mark.parametrize("value", [TOKEN, "other-token", " padded ", ""])
    def test_token_is_read_from_env_unchanged(self, value: str, monkeypatch: pytest.MonkeyPatch) -> None:
        monkeypatch.setenv("EXCHANGER_API_TOKEN", value)
        assert load_settings().api_token == value

    def test_token_defaults_to_empty_when_env_unset(self, monkeypatch: pytest.MonkeyPatch) -> None:
        monkeypatch.delenv("EXCHANGER_API_TOKEN", raising=False)
        assert load_settings().api_token == ""


class TestTokenSet:
    def test_only_backfill_restore_and_backup_need_the_token(self, start_app: StartApp, db_path: str) -> None:
        with start_app(TOKEN) as client:
            seed_rate(db_path, 1.0850)

            for path, params in GATED_REQUESTS:
                response = client.post(path, params=params)
                assert (path, response.status_code) == (path, 401)
                assert response.json() == UNAUTHORIZED

            favorite = {"provider": "cnb", "provider_symbol": "EURUSD"}
            response = client.post("/api/favorites", json=favorite)
            assert response.status_code == 200
            assert response.json() == favorite

            assert client.get("/api/backups").status_code == 200
            assert client.get("/api/health").status_code == 200
            assert client.post("/api/populate_symbols", params={"provider": "fcs"}).status_code == 200

    @pytest.mark.parametrize(
        "header",
        [
            b"",
            b"Bearer",
            b"Bearer ",
            b"s3cret-token",
            b"Basic s3cret-token",
            b"Bearer s3cret-toke",
            b"Bearer s3cret-token-2",
            b"Bearer x-s3cret-token",
            b"Bearer S3CRET-TOKEN",
            "Bearer \u00e9".encode(),
            b"Bearer \xff",  # Not valid UTF-8
        ],
    )
    def test_rejects_wrong_header(self, start_app: StartApp, header: bytes) -> None:
        with start_app(TOKEN) as client:
            for path, params in GATED_REQUESTS:
                response = client.post(path, params=params, headers={"Authorization": header})
                assert (path, response.status_code) == (path, 401)
                assert response.json() == UNAUTHORIZED

    def test_rejects_wrong_token_generated_at_run_time(self, start_app: StartApp) -> None:
        with start_app(TOKEN) as client:
            assert_all_gated(client, bearer(secrets.token_hex(16)))
            for index in range(len(TOKEN)):
                assert_all_gated(client, bearer(with_character_changed(TOKEN, index)))

    @pytest.mark.parametrize("value", ["anything", TOKEN])
    def test_only_the_authorization_header_carries_the_token(self, start_app: StartApp, value: str) -> None:
        with start_app(TOKEN) as client:
            for name in ("X-API-Token", "X-API-Key"):
                assert_all_gated(client, {name: value.encode()})
            for name in ("token", "api_token", "access_token"):
                assert_all_gated(client, {}, {name: value})

    @pytest.mark.parametrize("env_after_start", [None, "", "changed-token"])
    def test_token_is_fixed_when_the_app_starts(
        self, start_app: StartApp, monkeypatch: pytest.MonkeyPatch, env_after_start: str | None
    ) -> None:
        token = secrets.token_hex(16)
        with start_app(token) as client:
            if env_after_start is None:
                monkeypatch.delenv("EXCHANGER_API_TOKEN")
            else:
                monkeypatch.setenv("EXCHANGER_API_TOKEN", env_after_start)

            assert_all_gated(client, {})
            assert_all_gated(client, bearer("changed-token"))
            assert client.post(BACKUP[0], headers=bearer(token)).status_code == 200

    @pytest.mark.parametrize("headers", [{}, bearer("wrong")])
    @pytest.mark.parametrize("extra", [{}, {"symbols": "EURUSD"}])
    @pytest.mark.parametrize("provider", ["fcs", "cnb", "all"])
    def test_rejected_backfill_starts_no_job(
        self, start_app: StartApp, provider: str, extra: dict[str, str], headers: dict[str, bytes]
    ) -> None:
        with start_app(TOKEN) as client:
            params = {"provider": provider, "length": 5, **extra}
            response = client.post(BACKFILL[0], params=params, headers=headers)
            assert response.status_code == 401
            assert response.json() == UNAUTHORIZED

            tasks = client.get("/api/task_status").json()
            assert "backfill:fcs" not in tasks
            assert "backfill:cnb" not in tasks

    def test_every_other_route_stays_open(self, start_app: StartApp, db_path: str) -> None:
        with start_app(TOKEN) as client:
            seed_rate(db_path, 1.0850)
            for method, path, params, body in OPEN_REQUESTS:
                response = client.request(method, path, params=params, json=body)
                assert (method, path, response.status_code) == (method, path, 200)

    @pytest.mark.parametrize("token", CONFIGURED_TOKENS)
    def test_matching_header_passes_the_gate(self, start_app: StartApp, backup_dir: Path, token: str) -> None:
        with start_app(token) as client:
            assert_all_gated(client, {})
            for wrong in (secrets.token_hex(16), *(t for t in CONFIGURED_TOKENS if t != token)):
                assert_all_gated(client, bearer(wrong))

            response = client.post(BACKUP[0], headers=bearer(token))
            assert response.status_code == 200
            assert (backup_dir / response.json()["filename"]).exists()

            response = client.post(RESTORE_UNKNOWN[0], params=RESTORE_UNKNOWN[1], headers=bearer(token))
            assert response.status_code == 404

            response = client.post(BACKFILL[0], params=BACKFILL[1], headers=bearer(token))
            assert response.status_code == 200
            assert response.json()["scheduled"] is True

    def test_rejected_backup_writes_no_file(self, start_app: StartApp, backup_dir: Path) -> None:
        with start_app(TOKEN) as client:
            before = sorted(backup_dir.iterdir())
            assert client.post(BACKUP[0], headers=bearer("wrong")).status_code == 401
            assert sorted(backup_dir.iterdir()) == before

    def test_rejected_restore_leaves_data_and_accepted_restore_replaces_it(
        self, start_app: StartApp, db_path: str
    ) -> None:
        with start_app(TOKEN) as client:
            seed_rate(db_path, 1.0850)
            backup = client.post(BACKUP[0], headers=bearer(TOKEN))
            assert backup.status_code == 200
            params = {"timestamp": backup.json()["timestamp"]}
            seed_rate(db_path, 2.5)

            assert client.post(RESTORE_UNKNOWN[0], params=params, headers=bearer("wrong")).status_code == 401
            assert read_rate(client) == 2.5

            assert client.post(RESTORE_UNKNOWN[0], params=params, headers=bearer(TOKEN)).status_code == 200
            assert read_rate(client) == 1.0850


class TestTokenUnset:
    @pytest.mark.parametrize("env_value", [None, ""])
    @pytest.mark.parametrize("headers", [{}, bearer("anything"), bearer("")])
    def test_routes_stay_open(
        self, start_app: StartApp, backup_dir: Path, env_value: str | None, headers: dict[str, bytes]
    ) -> None:
        with start_app(env_value) as client:
            response = client.post(BACKUP[0], headers=headers)
            assert response.status_code == 200
            assert (backup_dir / response.json()["filename"]).exists()

            response = client.post(RESTORE_UNKNOWN[0], params=RESTORE_UNKNOWN[1], headers=headers)
            assert response.status_code == 404

            response = client.post(BACKFILL[0], params=BACKFILL[1], headers=headers)
            assert response.status_code == 200
            assert response.json()["scheduled"] is True
