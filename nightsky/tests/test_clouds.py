import io
from datetime import UTC, datetime
from urllib.error import HTTPError

import pytest
from helpers import AVEIRO, at, cut_short, fails, forecast, replies

from nightsky.clouds import fetch_clouds
from nightsky.night import Interval, Location

NIGHT = Interval(at(AVEIRO, 2026, 12, 31, 12, 40), at(AVEIRO, 2027, 1, 1, 12, 40))


def out_of_range(url, timeout):
    raise HTTPError(url, 400, "Bad Request", None, io.BytesIO())


def test_uses_the_nearest_hour():
    clouds = fetch_clouds(AVEIRO, NIGHT, forecast(range(48)))
    assert clouds.available
    assert clouds.at(datetime(2026, 12, 31, 20, 20, tzinfo=UTC)) == 20
    assert clouds.at(datetime(2026, 12, 31, 20, 40, tzinfo=UTC)) == 21


def test_keeps_only_the_hours_of_the_night():
    clouds = fetch_clouds(AVEIRO, NIGHT, forecast(range(48)))
    assert clouds.hourly[0].at == datetime(2026, 12, 31, 12, tzinfo=UTC)
    assert clouds.hourly[-1].at == datetime(2027, 1, 1, 13, tzinfo=UTC)


def test_sends_rounded_coordinates_over_https():
    urls = []

    def open_url(url, timeout):
        urls.append(url)
        return forecast(range(48))(url, timeout)

    fetch_clouds(Location(40.64123, -8.65456, "Europe/Lisbon"), NIGHT, open_url)
    [url] = urls
    assert url.startswith("https://api.open-meteo.com/v1/forecast?")
    assert "latitude=40.64&" in url and "longitude=-8.65&" in url


@pytest.mark.parametrize(
    "open_url",
    [
        fails,
        cut_short,
        out_of_range,
        replies("not json"),
        replies({}),
        replies([]),
        forecast([10] * 20 + [None] + [10] * 27),
        forecast([10] * 20),
    ],
)
def test_incomplete_forecast_is_unavailable(open_url):
    clouds = fetch_clouds(AVEIRO, NIGHT, open_url)
    assert not clouds.available
    assert clouds.reason
    assert clouds.at(NIGHT.start) is None
