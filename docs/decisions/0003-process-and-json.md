# 3. A process and JSON instead of a server

Date: 2026-12-31. Status: accepted.

## Context

Go needs results from Python about once an hour, and once for each command.

## Decision

Go runs `nightsky --json` and reads its output. JSON Schemas in `contract/` define the format.

## Why

- Nothing has to be started, supervised or kept on a port.
- A crash in Python affects one calculation. Lynceus keeps the last report for up to 6 hours and
  tries again.
- The format can be read, saved and tested with a file.

The schema alone would not notice a field that one side forgot. So Python must produce the shared
samples exactly, and Go must decode and encode them without losing anything. A change on one side
breaks the build.

## Costs

- Each calculation pays Python's start, part of the 0.5 s in decision 2.
- Changing the format means changing both sides and the version number.

## Alternatives

- **An HTTP or gRPC server:** faster per request, but one more service to keep alive for one request
  an hour.
- **Embedding Python in Go:** ties both builds together and makes a crash fatal.

## What would change it

Frequent requests, or results that must arrive continuously. The planned camera detector is such a
case: it will be one long process printing one JSON line per detection.
