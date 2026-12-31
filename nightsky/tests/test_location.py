import io
import json
from urllib.error import URLError

import pytest
from helpers import cut_short

from nightsky.__main__ import main
from nightsky.location import LocationUnavailable, location_from_ip


def replies(body):
    text = body if isinstance(body, str) else json.dumps(body)
    return lambda url, timeout: io.BytesIO(text.encode())


def fails(url, timeout):
    raise URLError("no network")


COIMBRA = {"loc": "40.2056,-8.4196", "city": "Coimbra", "timezone": "Europe/Lisbon"}


def test_uses_the_returned_location():
    location = location_from_ip(replies(COIMBRA))
    assert (location.latitude, location.longitude) == (40.2056, -8.4196)
    assert location.timezone == "Europe/Lisbon"
    assert location.name == "Coimbra"


def test_request_goes_over_https():
    urls = []

    def open_url(url, timeout):
        urls.append(url)
        return replies(COIMBRA)(url, timeout)

    location_from_ip(open_url)
    assert urls[0].startswith("https://")


@pytest.mark.parametrize(
    "open_url",
    [
        fails,
        cut_short,
        replies("this is not json"),
        replies({"bogon": True}),
        replies({**COIMBRA, "loc": "here"}),
        replies({**COIMBRA, "timezone": "Moon/Sea"}),
        replies([]),
    ],
)
def test_without_a_location_it_fails_instead_of_inventing_one(open_url):
    with pytest.raises(LocationUnavailable):
        location_from_ip(open_url)


def test_command_shows_the_location_used(capsys):
    assert main(["--date", "2026-12-24"], open_url=replies(COIMBRA)) == 0
    output = capsys.readouterr().out
    assert "Coimbra" in output
    assert "approximate" in output


def test_command_with_coordinates_stays_offline(capsys):
    arguments = ["--lat", "-33.87", "--lon", "151.21", "--timezone", "Australia/Sydney"]
    assert main([*arguments, "--date", "2026-08-12"], open_url=fails) == 0
    assert "17:23" in capsys.readouterr().out


def test_command_without_a_location_says_what_to_do(capsys):
    assert main([], open_url=fails) == 1
    assert "--lat" in capsys.readouterr().err


def test_command_rejects_incomplete_coordinates():
    with pytest.raises(SystemExit):
        main(["--lat", "40"], open_url=fails)
