"""Is the night worth going out for? The rules are ours; the numbers come from elsewhere."""

from collections.abc import Callable, Iterator
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta

from nightsky.clouds import Clouds
from nightsky.night import Interval, Night

CLEAR_PERCENT = 30
CLOUDY_PERCENT = 60
FAINT_MOON_PERCENT = 25
GOOD_HOURS = 2
FAIR_HOURS = 1
STEP = timedelta(minutes=5)


@dataclass(frozen=True)
class Verdict:
    value: str  # good, fair, poor or unknown
    best_period: Interval | None
    reasons: list[str]


def judge(night: Night, clouds: Clouds, since: datetime | None = None) -> Verdict:
    """The verdict for the whole night or, given since, for what is left of it."""
    if not night.darkness:
        return Verdict("poor", None, ["It never gets fully dark."])
    darkness = _remaining(night.darkness, since)
    if not darkness:
        return Verdict("poor", None, ["It is no longer fully dark."])
    if not clouds.available:
        return Verdict("unknown", None, [f"Clouds are unknown: {clouds.reason}."])

    faint_moon = night.moon.illumination <= FAINT_MOON_PERCENT

    def usable(limit: int) -> Callable[[datetime], bool]:
        def check(moment: datetime) -> bool:
            moonless = faint_moon or any(i.start <= moment < i.end for i in night.moonless)
            percent = clouds.at(moment)
            return moonless and percent is not None and percent <= limit

        return check

    clear = _longest(darkness, usable(CLEAR_PERCENT))
    hazy = _longest(darkness, usable(CLOUDY_PERCENT))
    if _hours(clear) >= GOOD_HOURS:
        value, best = "good", clear
    elif _hours(hazy) >= GOOD_HOURS:
        value, best = "fair", hazy
    elif _hours(clear) >= FAIR_HOURS:
        value, best = "fair", clear
    else:
        value, best = "poor", clear
    left = darkness != night.darkness
    return Verdict(value, best, _reasons(night, clouds, best, faint_moon, left))


def _remaining(darkness: list[Interval], since: datetime | None) -> list[Interval]:
    if since is None:
        return darkness
    return [
        Interval(since.astimezone(i.start.tzinfo), i.end) if i.start < since else i
        for i in darkness
        if since < i.end
    ]


def _longest(darkness: list[Interval], usable: Callable[[datetime], bool]) -> Interval | None:
    runs = [run for interval in darkness for run in _runs(interval, usable)]
    return max(runs, key=_hours, default=None)


def _runs(interval: Interval, usable: Callable[[datetime], bool]) -> Iterator[Interval]:
    # In UTC: adding to a local time goes wrong on the nights when clocks change.
    timezone = interval.start.tzinfo
    start, moment, end = None, interval.start.astimezone(UTC), interval.end.astimezone(UTC)
    while moment < end:
        if usable(moment):
            start = start or moment
        elif start:
            yield Interval(start.astimezone(timezone), moment.astimezone(timezone))
            start = None
        moment += STEP
    if start:
        yield Interval(start.astimezone(timezone), interval.end)


def _hours(period: Interval | None) -> float:
    return (period.end.timestamp() - period.start.timestamp()) / 3600 if period else 0


def _reasons(
    night: Night, clouds: Clouds, best: Interval | None, faint_moon: bool, left: bool
) -> list[str]:
    period = best or Interval(night.darkness[0].start, night.darkness[-1].end)
    percents = [h.percent for h in clouds.hourly if period.start <= h.at <= period.end]
    percents = percents or [clouds.at(period.start)]
    low, high = min(percents), max(percents)
    amount = f"{low}%" if low == high else f"{low}–{high}%"
    when = "in the best period" if best else "during the night"
    if best:
        minutes = round(_hours(best) * 60)
        reasons = [
            f"{minutes // 60}h{minutes % 60:02} of usable dark sky{' left' if left else ''}."
        ]
    else:
        reasons = [f"No usable dark sky{' left' if left else ''}."]
    reasons.append(f"Clouds {amount} {when}.")
    if faint_moon:
        reasons.append(f"The Moon is only {night.moon.illumination}% lit.")
    elif night.moonless == night.darkness:
        reasons.append("The Moon is down while it is dark.")
    elif night.moonless:
        reasons.append("The Moon is down for part of the night.")
    else:
        reasons.append(f"The Moon is up all night, {night.moon.illumination}% lit.")
    return reasons
