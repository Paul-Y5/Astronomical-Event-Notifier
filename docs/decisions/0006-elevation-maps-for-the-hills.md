# 6. Elevation maps for the hills

Date: 2026-12-31. Status: accepted.

## Context

A station pass at 20° is useless behind a 30° mountain. Lynceus needs the height of the terrain in
every direction, free and without a key.

## Decision

`nightsky/horizon.py` downloads Terrain Tiles from AWS and calculates the height of the terrain at
each degree of azimuth, from 100 m to 80 km. The result is saved for each place.

## Why

- **About 20 small images cover everything.** Asking for each point takes hundreds of requests.
- **Privacy:** the service sees map squares, not coordinates.
- **It works everywhere** except near the poles, and it is one simple file format.

The calculation includes the curve of the Earth and the bending of light by the air. Tests use
invented hills in known directions. Against the published position and height of the Matterhorn,
seen from Zermatt, it gives 17.5° where 18.5° is expected.

## Costs

- Pillow, to read the images.
- Our own geometry, which must be tested.
- The maps have no buildings or trees, and they smooth sharp peaks.

## Alternatives

- **[PVGIS](https://joint-research-centre.ec.europa.eu/photovoltaic-geographical-information-system-pvgis_en),
  from the European Commission,** documents a service that returns the horizon already calculated.
  It would need much less code. On the day of this decision it was closed for maintenance until
  4 January, so it could not be tried.
- **Open-Meteo's elevation service** takes 100 points in each request. It refused our test with
  "Too Many Requests" after a few.

## What would change it

PVGIS giving the same horizons as this code, for places on every continent.
