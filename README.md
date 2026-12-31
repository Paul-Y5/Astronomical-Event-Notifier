# Lynceus

Is it worth going out tonight to look at the sky? And will you be told before something worth seeing
happens?

Lynceus combines darkness, the Moon and the cloud forecast into one answer, and keeps running to
warn you about visible passes of the space station, meteor showers, planets at their best and close
asteroids. The name comes from the Accademia dei Lincei, whose member Galileo signed as "Linceo".

```
$ lynceus tonight --lat 51.48 --lon 0 --timezone Europe/London
51.48, 0.00, night of 31 Dec
FAIR: 5h00 of usable dark sky, 19:34–00:34
  Clouds 9–52% in the best period.
  The Moon is down for part of the night.
  Sunset 16:01, sunrise 08:06
  Full darkness 18:04–06:02
  Moon: last quarter, 38% lit, rises 02:01, sets 11:37
  Hills: NE 2°, E 6°, SE 5°, S 4°, SW 4°
  Sky brightness: 17.9 mag/arcsec² straight up, city sky
Events
  05:54  Quadrantids highest (64°); peak on 4 Jan, up to 80/hour in ideal conditions
Weather data by Open-Meteo.com
```

```
$ lynceus planets --year 2027 --lat 51.48 --lon 0 --timezone Europe/London
51.48, 0.00, 2027
  Mercury  no opposition      best  3 Nov 06:20, 11° high, SE, naked eye
  Venus    no opposition      best  1 Jan 07:20, 20° high, S, naked eye
  Mars     opposition 19 Feb  best 20 Feb 00:20, 54° high, S, naked eye
  Jupiter  opposition 11 Feb  best 11 Feb 00:20, 54° high, S, naked eye
  Saturn   opposition 18 Oct  best 18 Oct 00:50, 45° high, S, naked eye
  Uranus   opposition 30 Nov  best 29 Nov 23:50, 60° high, S, binoculars
  Neptune  opposition 28 Sep  best 28 Sep 01:00, 39° high, S, telescope
Hills: NE 2°, E 6°, SE 5°, S 4°, SW 4°
```

## Commands

| Command | What it does |
|---|---|
| `lynceus tonight` | A verdict for tonight, or for `--date`, with its reasons and events |
| `lynceus planets` | Opposition and best night of the year for each planet, where you are |
| `lynceus watch` | Keeps running and alerts in the terminal and on the desktop |
| `lynceus history` | Alerts already sent |

Without `--lat`, `--lon` and `--timezone`, the location is estimated from the IP address. If that
fails, the command stops: there is never a default place. `--offline` uses no network at all.

`watch` alerts once per event, also after a restart:

- **Tonight:** 2 hours before sunset, if the night is good or fair.
- **Space station:** 10 minutes before a visible pass.
- **Meteor showers:** on the night of the peak, 30 minutes before the best time.
- **Planets:** a week before an opposition or best night, and on that evening.
- **Asteroids:** when one passes closer than the Moon.
- **Artemis:** a monthly or weekly reminder, only with `--artemis`.

Events in the sky are left out when more than 60% clouds are forecast for that moment.

A night is **good** with at least 2 hours in a row of full darkness, at most 30% clouds, and the
Moon down or at most 25% lit. It is **fair** with 1 hour, or with 2 hours under up to 60% clouds.
Without a forecast the answer is **unknown**, never a guess.

**Hills** are measured all around you, up to 80 km away, from public elevation maps. Station passes
count only while they are above the hills, and the best night of each planet is one when you can
see it. In the deep valley of Lauterbrunnen, in Switzerland, Mercury "never clears the horizon in a
dark sky" in 2027. The first time in a new place takes a few seconds more; then it is saved.

**Sky brightness** says how much artificial light there is, from David Lorenz's light pollution
atlas. It is in mag/arcsec², the unit of sky quality meters: about 22 is a natural sky and 17 a big
city. It does not change the verdict. It is not the Bortle scale, which is judged by eye over the
whole sky; if you know the class of your place, `tonight --bortle 4` shows it beside the atlas.

## Install

You need Linux (macOS should work but is untested), [Go](https://go.dev) 1.25 or newer and [uv](https://docs.astral.sh/uv/).
Desktop alerts need `notify-send`; without it they appear only in the terminal.

```sh
git clone https://github.com/Paul-Y5/lynceus.git
cd lynceus
uv tool install ./nightsky
go install ./cmd/lynceus
```

`NASA_API_KEY` is optional: a free key from [api.nasa.gov](https://api.nasa.gov) raises the request
limit.

## How it works

```
lynceus (Go)                            nightsky (Python)
  commands, schedule, alert rules   →     Sun, Moon, darkness, meteors
  asteroids, history, delivery      ←     space station, planets, hills, clouds,
                                          sky brightness, verdict
                                   JSON
```

Each part uses the language that suits it, and each choice has a cost. The decisions are written
down, with what would change them:

1. [Go for the service](docs/decisions/0001-go-for-the-service.md)
2. [Python for the calculations](docs/decisions/0002-python-for-the-calculations.md)
3. [A process and JSON instead of a server](docs/decisions/0003-process-and-json.md)
4. [Libraries for orbits, our own code for judgement](docs/decisions/0004-libraries-for-orbits.md)
5. [Rust, planned for the camera](docs/decisions/0005-rust-for-the-camera.md)
6. [Elevation maps for the hills](docs/decisions/0006-elevation-maps-for-the-hills.md)
7. [Sky brightness, not a Bortle class](docs/decisions/0007-sky-brightness-not-bortle.md)

`contract/` holds the JSON Schema and samples that both languages are tested against.

**Planned, not built yet:** a detector in Rust that watches a real camera for meteors and
satellites. The `observation`, `detection` and `pipeline` packages are an earlier Go prototype of
it, with a simulated camera. No command uses them.

## Known limitations

- **Far north or south in summer:** when the sky never gets fully dark, `watch` can still suggest
  looking for a planet on the evening of its opposition, although it may be hard or impossible to
  see. An example is Helsinki in June. `tonight` is not affected: it answers "poor" and says that it
  never gets fully dark.
- **Buildings and trees** are not in the elevation maps. The maps also smooth sharp peaks: from
  Zermatt, the Matterhorn comes out 1° too low.
- **Hills and sky brightness need your coordinates.** An estimated location can be kilometres away,
  in another valley or in the middle of a city.
- **Sky brightness is a model** of the point straight up, from satellite data of 2025. Lights near you
  can make it worse, and it covers only 65° S to 75° N.
- **Sunset, moonrise and meteor showers** ignore hills. A hill does not make the sky darker, and
  meteors appear all over it.
- **The estimated location** can be wrong, above all behind a VPN. Give the coordinates to be sure.

## What leaves your computer

| Service | Receives | When |
|---|---|---|
| [ipinfo.io](https://ipinfo.io) | Your IP address | Only without coordinates |
| [Open-Meteo](https://open-meteo.com) | Coordinates rounded to about 1 km | Cloud forecast |
| [Terrain Tiles on AWS](https://registry.opendata.aws/terrain-tiles/) | Which map squares are around you, the smallest under 10 km wide | Once for each place, only with coordinates |
| [Light pollution atlas](https://djlorenz.github.io/astronomy/lp/) | Which 5° by 5° map square you are in | Once for each place, only with coordinates |
| [CelesTrak](https://celestrak.org) | Nothing about you beyond the request | Station orbit, about once a day |
| [NASA NeoWs](https://api.nasa.gov) | Your API key, if set | Asteroids |

## Development

```sh
go test ./...
uv run --directory nightsky pytest -q
```

To use nightsky without installing it, set `LYNCEUS_NIGHTSKY` to `nightsky/.venv/bin/nightsky`.

## Credits

Weather data by [Open-Meteo](https://open-meteo.com) (CC BY 4.0). Orbital data from CelesTrak.
Asteroids from NASA. Terrain from
Mapzen's Terrain Tiles; [NOTICE.md](NOTICE.md) credits their sources. Sky
brightness from the [light pollution atlas](https://djlorenz.github.io/astronomy/lp/) by David
Lorenz. Meteor showers from the International Meteor Organization. Positions
calculated with [Skyfield](https://rhodesmill.org/skyfield/) and JPL's DE421 ephemeris.

MIT License; see [LICENSE](LICENSE).
