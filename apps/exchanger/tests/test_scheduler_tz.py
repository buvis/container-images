"""Daily slots are read as local wall-clock time of the process `TZ`.

Pins `schedule` library behavior, which the deployment relies on when it sets
`TZ=Europe/Prague`.
"""

import os
import time
from datetime import datetime, timedelta, timezone
from typing import Callable, Generator

import pytest
import schedule

from app.scheduler import BackgroundScheduler


@pytest.fixture
def set_tz() -> Generator[Callable[[str], None], None, None]:
    original = os.environ.get("TZ")

    def apply(name: str) -> None:
        os.environ["TZ"] = name
        time.tzset()

    yield apply
    if original is None:
        os.environ.pop("TZ", None)
    else:
        os.environ["TZ"] = original
    time.tzset()


def next_runs(*slots: str) -> list[datetime]:
    """Next run of each slot, as naive local time, in the order scheduled."""
    scheduler = BackgroundScheduler()
    for slot in slots:
        scheduler.schedule_daily(slot, lambda: None)
    return [job.next_run for job in scheduler._scheduler.get_jobs()]


def to_utc_clock(local: datetime) -> tuple[int, int]:
    utc = local.astimezone(timezone.utc)
    return utc.hour, utc.minute


def test_prague_slots_run_at_local_time_one_or_two_hours_ahead_of_utc(
    set_tz: Callable[[str], None],
) -> None:
    set_tz("Europe/Prague")

    afternoon, morning = next_runs("16:30", "09:15")

    assert (afternoon.hour, afternoon.minute) == (16, 30)
    assert to_utc_clock(afternoon) in [(14, 30), (15, 30)]
    assert (morning.hour, morning.minute) == (9, 15)
    assert to_utc_clock(morning) in [(7, 15), (8, 15)]
    for run in (afternoon, morning):
        assert timedelta(0) < run - datetime.now() <= timedelta(hours=25)


def test_same_slot_under_utc_runs_at_that_utc_time(
    set_tz: Callable[[str], None],
) -> None:
    set_tz("UTC")

    [run] = next_runs("16:30")

    assert (run.hour, run.minute) == (16, 30)
    assert to_utc_clock(run) == (16, 30)


def test_no_slots_means_no_next_run() -> None:
    assert next_runs() == []


def test_out_of_range_slot_is_rejected() -> None:
    with pytest.raises(schedule.ScheduleValueError):
        next_runs("25:30")
