# nightsky

The calculations behind [Lynceus](../README.md). It also works alone and can be imported.

Tells you what tonight's sky will be like for astrophotography: sunset and sunrise, full darkness,
the Moon, dark hours without the Moon, and meteor showers. Everything is computed locally.

The text output does not know about clouds. `--json` adds the cloud forecast, a verdict and visible
passes of the space station, in the format defined in [`contract/`](../contract).

## Usage

```sh
uv run nightsky                          # current location
uv run nightsky --date 2026-12-31
uv run nightsky --json                   # full report
uv run nightsky --json --planets 2027    # oppositions and best nights
uv run nightsky --lat 38.72 --lon -9.14 --timezone Europe/Lisbon
uv run pytest
```

From any other folder, add `--directory` with the path of this one: `uv run --directory PATH nightsky`.

## Location

There is no default location. If the current one cannot be obtained, the program stops with an
error.

- **On a computer:** estimated from the IP address, with one HTTPS request to `ipinfo.io`. It gets
  the city right, but is wrong behind a VPN. With `--lat`, `--lon` and `--timezone` the text output
  makes no network request; `--json` needs `--offline` for that.
- **In ZE:** the phone app should send the GPS coordinates and time zone, and the runtime builds
  the `Location`. `nightsky/location.py` should not go into ZE.

## Connecting it to ZE (to do)

1. Record the decision: Galilei's scope, and either an exception to the phase order or waiting for
   phase 8.
2. App: ask for the location permission and send the location with the request. It does not use it
   today.
3. Runtime: a read-only (R0) tool that calls `compute_night` and `describe` through
   `asyncio.to_thread`. Decide where coordinates may be stored, because tool parameters are kept in
   the session history. ZE answers in Portuguese, so the text needs translating there.
4. Dependencies: `skyfield` and `skyfield-data` (includes the DE421 ephemeris, 17 MB, valid until
   2050).

## Sources

- Tests for the Sun, Moon and twilight: [U.S. Naval Observatory](https://aa.usno.navy.mil/data/).
- Tests for oppositions: [National Astronomical Observatory of Japan](https://eco.mtk.nao.ac.jp/cgi-bin/koyomi/cande/phenomena_en.cgi?lst=0&year=2027).
- Tests for station passes: PyEphem, with the same orbital elements.
- Clouds: [Open-Meteo](https://open-meteo.com). Station orbit: [CelesTrak](https://celestrak.org).
- Meteor showers: [IMO 2027 calendar](https://www.imo.net/files/meteor-shower/cal2027.pdf). Rates
  are typical values and vary from year to year.
- Flat horizon at sea level: hills and buildings are not considered.
