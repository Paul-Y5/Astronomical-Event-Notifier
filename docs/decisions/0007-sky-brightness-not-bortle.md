# 7. Sky brightness, not a Bortle class

Date: 2026-12-31. Status: accepted.

## Context

Light pollution decides what can be seen from a place. The first idea was to show its Bortle class,
from a free public service.

## Decision

`nightsky/brightness.py` reads David Lorenz's light pollution atlas and shows magnitudes per square
arcsecond with a short description. A Bortle class appears only when the user gives it.

## Why

- **The author asks for it.** The atlas models the brightness straight up. The Bortle scale is
  judged by eye over the whole sky, and he asks sites that use his maps not to mix them up.
- **The unit can be checked** with a sky quality meter.
- **Privacy and cost:** no key, and the service sees only a 5° by 5° square. Each place is
  downloaded once.

Our reading of the format gives the same values as the atlas's own page in six places in
Europe, North America and Oceania.

## Costs

- It is a personal site with an undocumented format and no stated licence. It can change or
  disappear; then the output says that the brightness is unavailable, and the rest still works.
- The descriptions, such as "rural sky", are ours.
- The year is fixed in the code and must be raised by hand.

## Alternatives

- **lightpollutionmap.info** has a query service, but the key must be asked for by email.
- **Converting to Bortle anyway:** many sites do it, with different tables. It would look more
  precise than it is.

## What would change it

An open service with a licence and a documented format.
