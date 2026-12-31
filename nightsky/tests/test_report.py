import json
from datetime import UTC, datetime, timedelta
from pathlib import Path

import numpy as np
import pytest
from helpers import AVEIRO, PORTO, TROMSO, at, fails, forecast, hill, light_map, replies, terrain
from jsonschema import Draft202012Validator

from nightsky.__main__ import main
from nightsky.brightness import BrightnessUnavailable
from nightsky.clouds import Clouds, fetch_clouds
from nightsky.horizon import FLAT, Horizon, HorizonUnavailable
from nightsky.iss import ISSUnavailable, visible_passes
from nightsky.night import night_bounds
from nightsky.report import night_report, planets_report
from nightsky.verdict import judge

CONTRACT = Path(__file__).parents[2] / "contract"
NOW = datetime(2026, 12, 31, 15, tzinfo=UTC)
COORDINATES = ["--lat", "40.64", "--lon", "-8.65", "--timezone", "Europe/Lisbon"]
[ELEMENTS] = json.loads((Path(__file__).parent / "data" / "iss.json").read_text())


def sample(name):
    return json.loads((CONTRACT / "samples" / f"{name}.json").read_text())


def validate(report, name):
    schema = json.loads((CONTRACT / f"{name}.schema.json").read_text())
    Draft202012Validator.check_schema(schema)
    Draft202012Validator(schema).validate(report)


def assert_same(actual, expected, path="report"):
    """Equal, but allowing times to differ by the rounding of another processor."""
    if isinstance(expected, dict):
        assert actual.keys() == expected.keys(), path
        for key in expected:
            assert_same(actual[key], expected[key], f"{path}.{key}")
    elif isinstance(expected, list):
        assert len(actual) == len(expected), path
        for i, pair in enumerate(zip(actual, expected, strict=True)):
            assert_same(*pair, f"{path}[{i}]")
    elif isinstance(expected, str) and "T" in expected and expected[:4].isdigit():
        difference = datetime.fromisoformat(actual) - datetime.fromisoformat(expected)
        assert abs(difference) <= timedelta(seconds=2), path
        assert actual[19:] == expected[19:], path
    else:
        assert actual == expected, path


def hills():
    altitudes = np.zeros(360)
    altitudes[80:101] = 14  # a hill in the east
    return Horizon(altitudes)


def sample_night():
    bounds = night_bounds(AVEIRO, NOW)
    clouds = fetch_clouds(AVEIRO, bounds, forecast([20] * 48))
    iss = visible_passes(AVEIRO, bounds, ELEMENTS, hills())
    return night_report(AVEIRO, NOW, clouds, iss, hills(), 20.8)


def test_night_matches_schema_and_sample():
    report = sample_night()
    validate(report, "night")
    assert_same(report, sample("night"))
    assert report["night_of"] == "2026-12-31"
    assert len(report["iss"]["passes"]) == 1


def test_planets_match_schema_and_sample():
    report = planets_report(PORTO, 2027, NOW, FLAT)
    validate(report, "planets")
    assert_same(report, sample("planets"))


def test_missing_sources_still_give_a_valid_report():
    clouds, iss = Clouds([], "no network"), ISSUnavailable("no network")
    dark = BrightnessUnavailable("no network")
    report = night_report(AVEIRO, NOW, clouds, iss, HorizonUnavailable("no network"), dark)
    validate(report, "night")
    assert report["verdict"]["value"] == "unknown"
    assert report["iss"] == {"status": "unavailable", "reason": "no network", "passes": []}
    assert report["clouds"] == {"status": "unavailable", "reason": "no network", "hourly": []}
    assert report["horizon"] == {"status": "unavailable", "reason": "no network", "hills": []}
    assert report["sky_brightness"] == {
        "status": "unavailable", "reason": "no network", "magnitude": None, "description": None
    }  # fmt: skip


def test_midnight_sun_gives_a_valid_report():

    now = at(TROMSO, 2026, 6, 21, 15)
    report = night_report(TROMSO, now, Clouds([], "no network"), [], FLAT, 20.8)
    validate(report, "night")
    assert report["sun"] == {"sets": None, "rises": None}
    assert report["verdict"]["value"] == "poor"


@pytest.fixture
def cache(tmp_path, monkeypatch):
    monkeypatch.setenv("XDG_CACHE_HOME", str(tmp_path))
    return tmp_path / "lynceus" / "iss.json"


def test_offline_makes_no_request(capsys, cache):
    def forbidden(url, timeout):
        raise AssertionError(url)

    assert main([*COORDINATES, "--json", "--offline"], open_url=forbidden) == 0
    report = json.loads(capsys.readouterr().out)
    assert report["clouds"]["status"] == "unavailable"
    assert report["iss"]["status"] == "unavailable"


def test_command_puts_the_sources_together(capsys, cache):
    def open_url(url, timeout):
        if "djlorenz" in url:
            return light_map(lambda rows, columns: 200)(url, timeout)
        if "elevation-tiles" in url:
            return terrain(hill(AVEIRO, east_km=10))(url, timeout)
        reply = replies([ELEMENTS]) if "celestrak" in url else forecast([20] * 48)
        return reply(url, timeout)

    assert main([*COORDINATES, "--json", "--date", "2026-12-31"], open_url=open_url) == 0
    report = json.loads(capsys.readouterr().out)
    validate(report, "night")
    assert report["verdict"]["value"] == "good"
    assert len(report["iss"]["passes"]) == 1
    generated = datetime.fromisoformat(report["generated_at"])
    assert abs(datetime.now(UTC) - generated) < timedelta(minutes=5)
    assert cache.exists()
    assert {h["direction"]: h["altitude"] for h in report["horizon"]["hills"]}["E"] == 6
    assert report["sky_brightness"]["magnitude"] == 21.12


def test_planets_command_uses_the_terrain(capsys, cache):
    everywhere = terrain(hill(AVEIRO, east_km=0.5, radius_km=0.45, height=9000))
    assert main([*COORDINATES, "--json", "--planets", "2027"], open_url=everywhere) == 0
    report = json.loads(capsys.readouterr().out)
    validate(report, "planets")
    assert {h["direction"]: h["altitude"] for h in report["horizon"]["hills"]}["E"] > 60


def test_planets_command(capsys, cache):
    assert main([*COORDINATES, "--json", "--planets", "2027"], open_url=fails) == 0
    report = json.loads(capsys.readouterr().out)
    validate(report, "planets")
    assert report["year"] == 2027
    assert report["horizon"]["status"] == "unavailable"


def test_json_mode_keeps_errors_off_stdout(capsys):
    assert main(["--json"], open_url=fails) == 1
    captured = capsys.readouterr()
    assert captured.out == ""
    assert "--lat" in captured.err


@pytest.mark.parametrize(
    "arguments",
    [
        [*COORDINATES, "--offline"],
        [*COORDINATES, "--planets", "2027"],
        [*COORDINATES, "--json", "--planets", "2027", "--date", "2027-01-01"],
        ["--json", "--offline"],
        [*COORDINATES, "--json", "--planets", "2051"],
        [*COORDINATES, "--json", "--date", "1890-01-01"],
    ],
)
def test_flags_that_do_not_go_together(arguments):
    with pytest.raises(SystemExit) as stopped:
        main(arguments, open_url=fails)
    assert stopped.value.code == 2


def test_the_verdict_starts_from_now_only_for_tonight(monkeypatch, capsys, cache):
    seen = []

    def spy(night, clouds, since=None):
        seen.append(since)
        return judge(night, clouds, since)

    monkeypatch.setattr("nightsky.report.judge", spy)
    main([*COORDINATES, "--json", "--offline"], open_url=fails)
    main([*COORDINATES, "--json", "--offline", "--date", "2026-12-31"], open_url=fails)
    assert abs(datetime.now(UTC) - seen[0]) < timedelta(minutes=5)
    assert seen[1] is None
