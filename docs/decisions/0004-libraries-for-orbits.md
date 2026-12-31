# 4. Libraries for orbits, our own code for judgement

Date: 2026-12-31. Status: accepted.

## Context

It is tempting to write the most important parts from scratch. Here, the most important calculations
are also the ones where mistakes are hardest to see.

## Decision

| From libraries and services | Written here |
|---|---|
| Positions of the Sun, Moon and planets (Skyfield, DE421) | Is the night worth it? |
| Orbit of the station (sgp4) | Can this pass really be seen? |
| Storage (SQLite), notifications (`notify-send`) | Which alerts, when, and never twice |
| Cloud forecast (Open-Meteo) | What to do when data is missing |

## Why

- Orbital mechanics is solved and well tested elsewhere. Rewriting it adds risk and no value.
- The judgement is what makes this program different, and no library has it. A station pass, for
  example, only counts if the station is above 10°, lit by the Sun, and the observer is in the dark.

## Costs

- The accuracy depends on others. Orbital data ages quickly, so passes more than 7 days from it are
  refused, not guessed.
- The thresholds, such as 30% clouds, are choices and not measurements. They are named constants.

## What would change it

Real observations that disagree with the verdicts. The thresholds would then be adjusted to them.
