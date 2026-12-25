import asyncio
import logging
from contextlib import asynccontextmanager
from pathlib import Path
from typing import AsyncIterator

import uvicorn
from fastapi import FastAPI, Request
from fastapi.responses import FileResponse, JSONResponse
from fastapi.staticfiles import StaticFiles

from app.config import Settings, configure_logging, load_settings
from app.database import SQLiteDatabase
from app.routes import create_router
from app.scheduler import BackgroundScheduler
from app.services.backfill import BackfillService
from app.services.symbols import SymbolsService
from app.sources.registry import SourceRegistry
from app.sources.fcs import FcsSource
from app.sources.cnb import CnbSource
from app.task_manager import TaskManager
from app.utils.retry import set_shutdown
from starlette.exceptions import HTTPException as StarletteHTTPException

logger = logging.getLogger(__name__)

BACKFILL_RETRY_INITIAL_SECONDS = 300
# ponytail: hourly cap so a long outage keeps retrying instead of backing off past the next scheduled run
BACKFILL_RETRY_MAX_SECONDS = 3600


class ShutdownRequested(Exception):
    """Raised when shutdown is requested during a background task."""
    pass


class Application:
    def __init__(self, settings: Settings):
        logger.debug("initializing app with db_path=%s", settings.db_path)
        self.settings = settings
        self.db = SQLiteDatabase(settings.db_path)
        self.task_manager = TaskManager()
        self.scheduler = BackgroundScheduler(settings.scheduler_tick_seconds)
        self._backfill_retry_delays: dict[str, int] = {}

        # Create source registry and register providers
        self.registry = SourceRegistry()
        self._register_sources(settings)

        # Create services
        self.backfill_service = BackfillService(
            db=self.db,
            registry=self.registry,
            auto_backfill_times=settings.auto_backfill_times,
        )
        self.symbols_service = SymbolsService(
            db=self.db,
            registry=self.registry,
            max_age_days=settings.symbols_max_age_days,
        )
        logger.debug("app initialized, providers=%s", self.registry.ids())

    def _register_sources(self, settings: Settings) -> None:
        """Register available rate sources based on configuration."""
        # FCS source (requires API key)
        if "fcs" in settings.provider_api_keys:
            logger.debug("registering fcs source")
            fcs_source = FcsSource(
                settings.provider_api_keys["fcs"],
                settings.rate_limit_wait,
            )
            self.registry.register(fcs_source)

        # CNB source (no auth needed)
        logger.debug("registering cnb source")
        cnb_source = CnbSource(fetch_delay=settings.provider_cnb_fetch_delay)
        self.registry.register(cnb_source)

    def start_backfill_if_idle(
        self, provider: str, symbols: list[str], length: int, retry_on_failure: bool = False
    ) -> bool:
        task_key = f"backfill:{provider}"

        def on_progress(data: str | dict) -> None:
            if self.task_manager.shutdown_requested:
                raise ShutdownRequested()
            if isinstance(data, dict):
                self.task_manager.update_status(task_key, **data)
            else:
                self.task_manager.update_status(task_key, message=data)

        def run() -> None:
            logger.info(f"Backfill started: provider={provider}, symbols={symbols}, days={length}")
            self.task_manager.update_status(task_key, per_symbol={})
            try:
                results, failures = self.backfill_service.backfill(
                    provider,
                    symbols,
                    length,
                    on_progress=on_progress,
                )
                total = sum(results.values())
                if not failures:
                    self.backfill_service.mark_done(provider)
                msg = f"Completed: {total} rows"
                if failures:
                    msg += f" ({len(failures)} failed: {', '.join(failures)})"
                if failures and retry_on_failure:
                    self._schedule_backfill_retry(provider, symbols, length)
                elif not failures:
                    self._backfill_retry_delays.pop(provider, None)
                self.task_manager.set_status(task_key, {
                    "status": "done",
                    "message": msg,
                    "per_symbol": results,
                    "rows_written": total,
                })
                logger.info(f"Backfill completed: {total} rows, {len(failures)} failures")
            except ShutdownRequested:
                logger.info(f"Backfill {provider} interrupted by shutdown")
                self.task_manager.set_status(task_key, {"status": "cancelled", "message": "Shutdown requested"})
            except Exception as e:
                logger.error(f"Backfill {provider} failed: {e}")
                if retry_on_failure:
                    self._schedule_backfill_retry(provider, symbols, length)
                self.task_manager.set_status(task_key, {"status": "error", "message": str(e)})

        return self.task_manager.start_if_idle(task_key, run)

    def _schedule_backfill_retry(self, provider: str, symbols: list[str], length: int) -> None:
        delay = self._backfill_retry_delays.get(provider, BACKFILL_RETRY_INITIAL_SECONDS)
        self._backfill_retry_delays[provider] = min(delay * 2, BACKFILL_RETRY_MAX_SECONDS)
        logger.info("Backfill %s failed, retrying in %d s", provider, delay)
        self.scheduler.schedule_once(
            delay,
            lambda: self.start_backfill_if_idle(provider, symbols, length, retry_on_failure=True),
        )

    def _build_backfill_map(self) -> dict[str, list[str]]:
        """Build map of provider → symbols for backfill.

        Combines explicit provider:symbol entries and favorites.
        """
        result: dict[str, list[str]] = {}

        # Add explicit provider:symbol entries
        for provider, symbols in self.settings.symbols.items():
            for sym in symbols:
                if sym not in result.get(provider, []):
                    result.setdefault(provider, []).append(sym)

        # Add favorites (provider-specific)
        for fav in self.db.list_favorites():
            provider = fav["provider"]
            sym = fav["provider_symbol"]
            if sym not in result.get(provider, []):
                result.setdefault(provider, []).append(sym)

        return result

    def _start_populate_then_backfill(self, provider: str) -> bool:
        """Start symbol population in background, then trigger backfill when done."""
        task_key = f"populate_symbols:{provider}"

        def on_progress(msg: str) -> None:
            if self.task_manager.shutdown_requested:
                raise ShutdownRequested()
            self.task_manager.update_status(task_key, message=msg)

        def run() -> None:
            logger.info(f"Populate symbols started: provider={provider}")
            try:
                results = self.symbols_service.populate(provider, on_progress=on_progress)
                total = sum(results.values())
                self.task_manager.set_status(task_key, {
                    "status": "done",
                    "message": f"Completed: {total} symbols",
                })
                logger.info(f"Populate symbols completed: {total} symbols")
                # Chain backfill after population
                actual_symbols: list[str] = []
                # Get explicit symbols for this provider
                for sym in self.settings.symbols.get(provider, []):
                    if sym not in actual_symbols:
                        actual_symbols.append(sym)
                # Include favorites for this provider
                for fav in self.db.list_favorites():
                    if fav["provider"] == provider and fav["provider_symbol"] not in actual_symbols:
                        actual_symbols.append(fav["provider_symbol"])
                if actual_symbols:
                    self.start_backfill_if_idle(
                        provider, actual_symbols, self.settings.auto_backfill_days, retry_on_failure=True
                    )
            except ShutdownRequested:
                logger.info(f"Populate symbols {provider} interrupted by shutdown")
                self.task_manager.set_status(task_key, {"status": "cancelled", "message": "Shutdown requested"})
            except Exception as e:
                logger.error(f"Populate symbols {provider} failed: {e}")
                self.task_manager.set_status(task_key, {"status": "error", "message": str(e)})

        return self.task_manager.start_if_idle(task_key, run)

    def startup(self) -> None:
        logger.debug(
            "startup: symbols=%s, backfill_times=%s",
            self.settings.symbols,
            self.settings.auto_backfill_times,
        )

        # Populate symbols first (required before backfill) - only if stale/missing
        # Include all providers that have explicit symbols OR favorites
        providers_to_check = set(self.settings.symbols.keys())
        if self.db.list_favorites():
            providers_to_check.update(self.registry.ids())

        providers_needing_population = [
            p for p in providers_to_check
            if self.registry.get(p) and self.symbols_service.needs_population(p)
        ]

        if providers_needing_population:
            for provider in providers_needing_population:
                self._start_populate_then_backfill(provider)
        else:
            logger.debug("symbols up to date, skipping population")
            # Build combined backfill map: provider → symbols
            backfill_map = self._build_backfill_map()
            # Auto-backfill configured symbols per provider (only if needed)
            for provider, symbols in backfill_map.items():
                if not self.registry.get(provider):
                    logger.warning("provider %s not registered, skipping symbols: %s", provider, symbols)
                elif not self.backfill_service.needs_backfill(provider):
                    logger.debug("backfill for %s already done today, skipping", provider)
                else:
                    # Use checkpoint length if resuming, otherwise auto_backfill_days
                    checkpoint = self.db.get_backfill_checkpoint(provider)
                    resuming = checkpoint and checkpoint.get("last_symbol_idx", -1) >= 0
                    length = checkpoint.get("length", self.settings.auto_backfill_days) if resuming else self.settings.auto_backfill_days
                    self.start_backfill_if_idle(provider, symbols, length, retry_on_failure=True)

        def scheduled_task() -> None:
            logger.debug("scheduled task triggered")
            backfill_map = self._build_backfill_map()
            for provider in self.registry.ids():
                if self.symbols_service.needs_population(provider):
                    # Population chains backfill when done
                    self._start_populate_then_backfill(provider)
                elif provider in backfill_map and self.backfill_service.needs_backfill(provider):
                    self.start_backfill_if_idle(
                        provider, backfill_map[provider], self.settings.auto_backfill_days,
                        retry_on_failure=True,
                    )

        for backfill_time in self.settings.auto_backfill_times:
            self.scheduler.schedule_daily(backfill_time, scheduled_task)
        self.scheduler.start()
        logger.info("app started, scheduler running")

    def shutdown(self) -> None:
        logger.debug("shutting down")
        set_shutdown()  # Interrupt any rate-limit waits
        self.scheduler.stop()
        self.task_manager.shutdown()
        self.db.close()
        logger.info("app shutdown complete")


def create_app(settings: Settings | None = None) -> FastAPI:
    if settings is None:
        settings = load_settings()

    configure_logging(settings.log_level)
    logger.debug("log_level=%s", settings.log_level)

    application = Application(settings)

    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        application.task_manager.set_event_loop(asyncio.get_running_loop())
        application.startup()
        yield
        application.shutdown()

    fastapi_app = FastAPI(
        title="Exchanger",
        description="Multi-provider caching proxy for exchange rates",
        version="0.1.0",
        lifespan=lifespan,
    )

    router = create_router(
        settings=application.settings,
        db=application.db,
        task_manager=application.task_manager,
        backfill_service=application.backfill_service,
        symbols_service=application.symbols_service,
        registry=application.registry,
    )
    fastapi_app.include_router(router, prefix="/api")
    static_directory = Path(__file__).resolve().parent / "static"
    fastapi_app.mount("/", StaticFiles(directory=static_directory, html=True), name="static")

    @fastapi_app.exception_handler(StarletteHTTPException)
    async def spa_fallback(request: Request, exc: StarletteHTTPException) -> FileResponse | JSONResponse:
        if exc.status_code == 404 and not request.url.path.startswith("/api"):
            return FileResponse(static_directory / "index.html")
        return JSONResponse(status_code=exc.status_code, content={"detail": exc.detail})

    @fastapi_app.exception_handler(Exception)
    async def unhandled_exception_handler(request: Request, exc: Exception) -> JSONResponse:
        logger.exception("Unhandled exception on %s %s", request.method, request.url.path)
        return JSONResponse(status_code=500, content={"detail": "Internal server error"})

    return fastapi_app


def get_app() -> FastAPI:
    """Factory function for uvicorn."""
    return create_app()


if __name__ == "__main__":
    uvicorn.run("app.main:get_app", factory=True, host="0.0.0.0", port=8000)
