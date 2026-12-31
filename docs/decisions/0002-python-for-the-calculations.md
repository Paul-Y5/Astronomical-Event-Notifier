# 2. Python for the calculations

Date: 2026-12-31. Status: accepted.

## Context

The program needs the Sun, Moon, planets and space station as seen from any place, to the minute.
An error of a few minutes is easy to make and hard to notice.

## Decision

Everything astronomical is in `nightsky`, in Python, with Skyfield.

## Why

- Skyfield handles positions, satellites, sunlight on satellites and magnitudes in one library.
- `nightsky` already existed, with tests against the U.S. Naval Observatory. Planet oppositions are
  checked against the National Astronomical Observatory of Japan, and station passes against
  PyEphem, an independent library.
- It can also be imported directly by other Python projects.

## Costs

- Starting Python and loading the ephemeris takes time. Measured on an Intel i7-1355U with Python
  3.12, median of 10 runs, offline: **0.5 s** for a night with station passes and **2.6 s** for a
  year of planets.
- Memory needs attention. The first version of the planets calculation peaked at 1.2 GB; working in
  blocks brought it to about 230 MB in the same time. A test now guards this.
- NumPy uses every core by default, for 6 times the processor time and no gain. Lynceus limits it to
  one.

## What would change it

Needing results many times per second. Once an hour, half a second does not matter.
