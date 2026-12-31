"""Hourly cloud forecast from Open-Meteo (open-meteo.com, CC BY 4.0).

A forecast with gaps is treated as no forecast: a missing hour must never look like a clear one.
"""

import json
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from http.client import HTTPException
from urllib.parse import urlencode
from urllib.request import urlopen

from nightsky.night import Interval, Location

SERVICE = "https://api.open-meteo.com/v1/forecast"
HOUR = timedelta(hours=1)


@dataclass(frozen=True)
class CloudHour:
    at: datetime
    percent: int


@dataclass(frozen=True)
class Clouds:
    hourly: list[CloudHour]
    reason: str | None = None  # why there is no forecast

    @property
    def available(self) -> bool:
        return self.reason is None

    def at(self, moment: datetime) -> int | None:
        if not self.hourly:
            return None
        nearest = min(self.hourly, key=lambda hour: abs(hour.at - moment))
        return nearest.percent if abs(nearest.at - moment) <= HOUR else None


def fetch_clouds(location: Location, night: Interval, open_url=urlopen) -> Clouds:
    first = night.start.astimezone(UTC).replace(minute=0, second=0, microsecond=0)
    last = night.end.astimezone(UTC).replace(minute=0, second=0, microsecond=0) + HOUR
    query = urlencode(
        {
            # Two decimals, about 1 km: enough for clouds without sharing the exact place.
            "latitude": f"{location.latitude:.2f}",
            "longitude": f"{location.longitude:.2f}",
            "hourly": "cloud_cover",
            "timezone": "UTC",
            "start_date": first.date().isoformat(),
            "end_date": last.date().isoformat(),
        }
    )
    try:
        with open_url(f"{SERVICE}?{query}", timeout=10) as response:
            hourly = json.load(response)["hourly"]
        percents = {
            datetime.fromisoformat(time).replace(tzinfo=UTC): percent
            for time, percent in zip(hourly["time"], hourly["cloud_cover"], strict=True)
        }
    except (OSError, HTTPException) as error:
        return Clouds([], f"no cloud forecast for this night ({error})")
    except (ValueError, KeyError, TypeError, AttributeError):
        return Clouds([], "the cloud forecast could not be read")

    hours = [first + i * HOUR for i in range(round((last - first) / HOUR) + 1)]
    if any(not isinstance(percents.get(hour), int | float) for hour in hours):
        return Clouds([], "the cloud forecast does not cover the whole night")
    return Clouds([CloudHour(hour, round(percents[hour])) for hour in hours])
