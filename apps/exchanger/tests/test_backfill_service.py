from datetime import date, datetime, time, timedelta, timezone
from typing import Callable

import pytest

from app.database import SQLiteDatabase
from app.models import Symbol, SymbolInfo, SymbolType
from app.services.backfill import BackfillService
from app.sources.registry import SourceRegistry


class FixedDatetime(datetime):
    """datetime whose now() is pinned to 2024-06-01 17:00 for deterministic tests."""

    @classmethod
    def now(cls, tz=None):
        base = datetime(2024, 6, 1, 17, 0)
        return base.replace(tzinfo=tz) if tz else base


class MockSource:
    def __init__(self, source_id: str, symbols: list[SymbolInfo], history: dict[str, dict[str, float]] | None = None):
        self._source_id = source_id
        self._symbols = symbols
        self._history = history or {}

    @property
    def source_id(self) -> str:
        return self._source_id

    def available_symbols(
        self, on_progress: Callable[[str], None] | None = None
    ) -> list[str]:
        return [s.symbol for s in self._symbols]

    def fetch_history(
        self,
        symbols: list[str],
        days: int,
        on_progress: Callable[[str], None] | None = None,
        on_rates: Callable[[str, str, float], None] | None = None,
        symbol_types: dict[str, SymbolType] | None = None,
    ) -> dict[str, dict[str, float]]:
        result = {}
        for sym in symbols:
            if sym in self._history:
                result[sym] = self._history[sym]
                if on_rates:
                    for date_str, rate in self._history[sym].items():
                        on_rates(sym, date_str, rate)
        return result

    def fetch_rate(self, symbol: str, dt: date) -> float | None:
        date_str = dt.strftime("%Y-%m-%d")
        if symbol in self._history and date_str in self._history[symbol]:
            return self._history[symbol][date_str]
        return None

    def list_symbols(
        self, on_progress: Callable[[str], None] | None = None
    ) -> list[SymbolInfo]:
        return self._symbols

    def get_symbol_info(self, symbol: str) -> SymbolInfo | None:
        for s in self._symbols:
            if s.symbol == symbol:
                return s
        return None

    def estimate_work_units(self, symbol_count: int, days: int) -> int:
        return symbol_count  # Simple mock: 1 unit per symbol


def _setup_symbols(db: SQLiteDatabase, provider: str, symbols: list[tuple[str, str]]) -> None:
    db.populate_symbols(provider, [
        Symbol(provider=provider, symbol=sym, provider_symbol=sym, type=sym_type, name=sym)
        for sym_type, sym in symbols
    ])
    db.commit()


class RecordingSource(MockSource):
    """MockSource that records every fetched symbol and raises for the failing ones."""

    def __init__(self, symbols: list[str], failing: tuple[str, ...] = (), empty: tuple[str, ...] = ()) -> None:
        infos = [SymbolInfo(symbol=s, provider_symbol=s, type="forex", name=s) for s in symbols]
        history = {s: {"2024-01-15": float(n)} for n, s in enumerate(symbols, start=1) if s not in empty}
        super().__init__("fcs", infos, history)
        self._failing = failing
        self.fetched: list[str] = []

    def fetch_history(self, symbols, days, on_progress=None, on_rates=None, symbol_types=None):
        self.fetched.extend(symbols)
        if any(s in self._failing for s in symbols):
            raise ConnectionError("API down")
        return super().fetch_history(symbols, days, on_progress, on_rates, symbol_types)


class Interrupted(BaseException):
    """Stands for the process stopping in the middle of a run."""


def _service_for(db: SQLiteDatabase, source: MockSource) -> BackfillService:
    registry = SourceRegistry()
    registry.register(source)
    return BackfillService(db=db, registry=registry, auto_backfill_times=("16:30",))


class TestBackfillService:
    def test_backfill_single_provider(self, temp_db: SQLiteDatabase) -> None:
        _setup_symbols(temp_db, "fcs", [("forex", "EURUSD")])

        history = {"EURUSD": {"2024-01-15": 1.0850, "2024-01-14": 1.0840}}
        source = MockSource("fcs", [SymbolInfo(symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")], history)
        registry = SourceRegistry()
        registry.register(source)

        service = BackfillService(db=temp_db, registry=registry)
        results, failures = service.backfill("fcs", ["EURUSD"], length=5)

        assert results["fcs:EURUSD"] == 2
        assert failures == []
        assert temp_db.get_rate("2024-01-15", "EURUSD", "fcs") == 1.0850

    def test_backfill_all_providers(self, temp_db: SQLiteDatabase) -> None:
        _setup_symbols(temp_db, "fcs", [("forex", "EURUSD")])
        _setup_symbols(temp_db, "cnb", [("forex", "EURCZK")])

        fcs_source = MockSource(
            "fcs",
            [SymbolInfo(symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")],
            {"EURUSD": {"2024-01-15": 1.0850}},
        )
        cnb_source = MockSource(
            "cnb",
            [SymbolInfo(symbol="EURCZK", provider_symbol="EURCZK", type="forex", name="Euro CZK")],
            {"EURCZK": {"2024-01-15": 25.5}},
        )

        registry = SourceRegistry()
        registry.register(fcs_source)
        registry.register(cnb_source)

        service = BackfillService(db=temp_db, registry=registry)
        results, failures = service.backfill("all", [], length=5)

        assert "fcs:EURUSD" in results
        assert "cnb:EURCZK" in results
        assert failures == []

    def test_backfill_uses_all_source_symbols_when_none_specified(self, temp_db: SQLiteDatabase) -> None:
        _setup_symbols(temp_db, "fcs", [("forex", "EURUSD"), ("crypto", "BTCUSD")])

        history = {
            "EURUSD": {"2024-01-15": 1.0850},
            "BTCUSD": {"2024-01-15": 42000.0},
        }
        source = MockSource(
            "fcs",
            [SymbolInfo(symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro"), SymbolInfo(symbol="BTCUSD", provider_symbol="BTCUSD", type="crypto", name="BTC")],
            history,
        )
        registry = SourceRegistry()
        registry.register(source)

        service = BackfillService(db=temp_db, registry=registry)
        results, failures = service.backfill("fcs", [], length=5)

        assert "fcs:EURUSD" in results
        assert "fcs:BTCUSD" in results
        assert failures == []

    def test_backfill_filters_to_available_symbols(self, temp_db: SQLiteDatabase) -> None:
        _setup_symbols(temp_db, "fcs", [("forex", "EURUSD")])

        history = {"EURUSD": {"2024-01-15": 1.0850}}
        source = MockSource("fcs", [SymbolInfo(symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")], history)
        registry = SourceRegistry()
        registry.register(source)

        service = BackfillService(db=temp_db, registry=registry)
        # Request symbols that include one not available
        results, failures = service.backfill("fcs", ["EURUSD", "GBPUSD"], length=5)

        assert "fcs:EURUSD" in results
        assert "fcs:GBPUSD" not in results

    def test_backfill_with_progress_callback(self, temp_db: SQLiteDatabase) -> None:
        _setup_symbols(temp_db, "fcs", [("forex", "EURUSD")])

        source = MockSource("fcs", [SymbolInfo(symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")], {"EURUSD": {"2024-01-15": 1.0850}})
        registry = SourceRegistry()
        registry.register(source)

        service = BackfillService(db=temp_db, registry=registry)
        updates: list = []
        service.backfill("fcs", ["EURUSD"], length=5, on_progress=updates.append)

        assert len(updates) > 0
        # Progress now returns dicts with message/progress/progress_detail
        messages = [u.get("message", "") if isinstance(u, dict) else u for u in updates]
        assert any("EURUSD" in m for m in messages)

    def test_backfill_unknown_provider(self, temp_db: SQLiteDatabase) -> None:
        registry = SourceRegistry()
        service = BackfillService(db=temp_db, registry=registry)

        results, failures = service.backfill("unknown", ["EURUSD"], length=5)
        assert results == {}
        assert failures == []

    def test_provider_without_symbols_returns_empty_results_and_failures(self, temp_db: SQLiteDatabase) -> None:
        _setup_symbols(temp_db, "cnb", [("forex", "EURCZK")])
        source = RecordingSource(["EURUSD"])
        service = _service_for(temp_db, source)

        assert service.backfill("fcs", [], length=5) == ({}, [])
        assert source.fetched == []

    def test_backfill_stores_rates_in_db(self, temp_db: SQLiteDatabase) -> None:
        _setup_symbols(temp_db, "fcs", [("forex", "EURUSD")])

        history = {"EURUSD": {"2024-01-15": 1.0850}}
        source = MockSource("fcs", [SymbolInfo(symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")], history)
        registry = SourceRegistry()
        registry.register(source)

        service = BackfillService(db=temp_db, registry=registry)
        service.backfill("fcs", ["EURUSD"], length=5)

        rate = temp_db.get_rate("2024-01-15", "EURUSD", "fcs")
        assert rate == 1.0850


class TestNeedsBackfill:
    def test_needs_backfill_no_record(self, temp_db: SQLiteDatabase) -> None:
        registry = SourceRegistry()
        service = BackfillService(db=temp_db, registry=registry, auto_backfill_times=("16:30",))
        assert service.needs_backfill("fcs") is True

    def test_needs_backfill_done_yesterday(self, temp_db: SQLiteDatabase) -> None:
        registry = SourceRegistry()
        service = BackfillService(db=temp_db, registry=registry, auto_backfill_times=("16:30",))

        yesterday = datetime.now(timezone.utc) - timedelta(days=1)
        temp_db.set_backfill_done_at("fcs", yesterday.isoformat())
        temp_db.commit()

        assert service.needs_backfill("fcs") is True

    def test_needs_backfill_done_today_after_scheduled(self, temp_db: SQLiteDatabase) -> None:
        registry = SourceRegistry()
        service = BackfillService(db=temp_db, registry=registry, auto_backfill_times=("16:30",))

        # Done today at 17:00 (after 16:30)
        now = datetime.now(timezone.utc)
        done_at = now.replace(hour=17, minute=0, second=0, microsecond=0)
        temp_db.set_backfill_done_at("fcs", done_at.isoformat())
        temp_db.commit()

        assert service.needs_backfill("fcs") is False

    def test_needs_backfill_multiple_times_second_slot(
        self, temp_db: SQLiteDatabase, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """A later daily slot re-triggers backfill even after an earlier same-day run."""
        import app.services.backfill as backfill_mod

        monkeypatch.setattr(backfill_mod, "datetime", FixedDatetime)  # now = 17:00

        registry = SourceRegistry()
        service = BackfillService(
            db=temp_db, registry=registry, auto_backfill_times=("08:00", "16:30")
        )

        # Ran today at 09:00 (after 08:00, before 16:30). 16:30 slot has since passed.
        temp_db.set_backfill_done_at("fcs", "2024-06-01T09:00:00")
        temp_db.commit()
        assert service.needs_backfill("fcs") is True

        # Ran today at 16:45 (after the last passed slot) → nothing due.
        temp_db.set_backfill_done_at("fcs", "2024-06-01T16:45:00")
        temp_db.commit()
        assert service.needs_backfill("fcs") is False

    def test_mark_done_records_timestamp(self, temp_db: SQLiteDatabase) -> None:
        registry = SourceRegistry()
        service = BackfillService(db=temp_db, registry=registry, auto_backfill_times=("16:30",))

        assert temp_db.get_backfill_done_at("fcs") is None
        service.mark_done("fcs")
        assert temp_db.get_backfill_done_at("fcs") is not None


class TestCheckpointResume:
    def test_checkpoint_saved_and_cleared(self, temp_db: SQLiteDatabase) -> None:
        """Checkpoint is cleared after successful completion."""
        _setup_symbols(temp_db, "fcs", [("forex", "EURUSD")])
        source = MockSource("fcs", [SymbolInfo(symbol="EURUSD", provider_symbol="EURUSD", type="forex", name="Euro")], {"EURUSD": {"2024-01-15": 1.0}})
        registry = SourceRegistry()
        registry.register(source)

        service = BackfillService(db=temp_db, registry=registry)
        service.backfill("fcs", ["EURUSD"], length=5)

        assert temp_db.get_backfill_checkpoint("fcs") is None

    def test_checkpoint_resumes_from_failure(self, temp_db: SQLiteDatabase) -> None:
        """After partial failure, checkpoint lets next run skip completed symbols."""
        _setup_symbols(temp_db, "fcs", [("forex", "EURUSD"), ("forex", "GBPUSD")])

        # First source fails on GBPUSD
        class FailOnSecondSource:
            source_id = "fcs"
            call_count = 0

            def fetch_history(self, symbols, days, on_progress=None, on_rates=None, symbol_types=None):
                self.call_count += 1
                sym = symbols[0]
                if sym == "GBPUSD":
                    raise ConnectionError("API down")
                return {sym: {"2024-01-15": 1.0}}

            def available_symbols(self, on_progress=None):
                return ["EURUSD", "GBPUSD"]

            def estimate_work_units(self, symbol_count, days):
                return symbol_count * days

        failing_source = FailOnSecondSource()
        registry = SourceRegistry()
        registry.register(failing_source)

        service = BackfillService(db=temp_db, registry=registry)
        results, failures = service.backfill("fcs", ["EURUSD", "GBPUSD"], length=5)

        assert "fcs:EURUSD" in results
        assert "GBPUSD" in failures

    def test_partial_failure_keeps_rewound_checkpoint_until_healthy_run(self, temp_db: SQLiteDatabase) -> None:
        _setup_symbols(temp_db, "fcs", [("forex", "EURUSD"), ("forex", "GBPUSD")])
        symbols = ["EURUSD", "GBPUSD"]
        failing = _service_for(temp_db, RecordingSource(symbols, failing=("GBPUSD",)))

        _, failures = failing.backfill("fcs", symbols, length=5)

        assert failures == ["GBPUSD"]
        assert temp_db.get_backfill_checkpoint("fcs") == {"last_symbol_idx": -1, "length": 5}
        failing.mark_done("fcs")  # only the checkpoint can keep the provider due now
        assert failing.needs_backfill("fcs") is True

        healthy = RecordingSource(symbols)
        _, failures = _service_for(temp_db, healthy).backfill("fcs", symbols, length=5)

        assert failures == []
        assert healthy.fetched == symbols
        assert temp_db.get_backfill_checkpoint("fcs") is None

    def test_full_run_after_failed_subset_fetches_all_symbols(self, temp_db: SQLiteDatabase) -> None:
        symbols = ["EURUSD", "GBPUSD", "CHFUSD"]
        _setup_symbols(temp_db, "fcs", [("forex", s) for s in symbols])
        failing = RecordingSource(symbols, failing=("GBPUSD",))
        _service_for(temp_db, failing).backfill("fcs", ["GBPUSD"], length=9)

        assert temp_db.get_backfill_checkpoint("fcs") == {"last_symbol_idx": -1, "length": 9}

        healthy = RecordingSource(symbols)
        _service_for(temp_db, healthy).backfill("fcs", [], length=9)

        assert sorted(healthy.fetched) == sorted(symbols)
        assert temp_db.get_backfill_checkpoint("fcs") is None

    @pytest.mark.parametrize("empty", [(), ("GBPUSD",)], ids=["later_success", "later_empty_history"])
    def test_run_interrupted_after_failure_is_refetched_from_start(
        self, temp_db: SQLiteDatabase, empty: tuple[str, ...]
    ) -> None:
        symbols = ["EURUSD", "GBPUSD", "CHFUSD"]
        _setup_symbols(temp_db, "fcs", [("forex", s) for s in symbols])
        failing = RecordingSource(symbols, failing=("EURUSD",), empty=empty)

        def stop_before_third(update) -> None:
            if "CHFUSD" in str(update):
                raise Interrupted

        with pytest.raises(Interrupted):
            _service_for(temp_db, failing).backfill("fcs", symbols, length=5, on_progress=stop_before_third)

        assert failing.fetched == ["EURUSD", "GBPUSD"]
        assert temp_db.get_backfill_checkpoint("fcs") == {"last_symbol_idx": -1, "length": 5}

        healthy = RecordingSource(symbols)
        _service_for(temp_db, healthy).backfill("fcs", symbols, length=5)

        assert healthy.fetched == symbols
        assert temp_db.get_backfill_checkpoint("fcs") is None

    def test_needs_backfill_true_with_checkpoint(self, temp_db: SQLiteDatabase) -> None:
        """needs_backfill returns True when checkpoint exists."""
        import json
        temp_db.set_backfill_checkpoint("fcs", {"last_symbol_idx": 0, "length": 5})
        temp_db.commit()

        registry = SourceRegistry()
        service = BackfillService(db=temp_db, registry=registry, auto_backfill_times=("16:30",))
        assert service.needs_backfill("fcs") is True
