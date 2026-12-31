# 1. Go for the service

Date: 2026-12-31. Status: accepted.

## Context

`lynceus watch` runs for days. It refreshes several sources at different rates, survives network
failures, stores a history and sends alerts. An earlier project already had a tested event bus,
SQLite store and notifier in Go.

## Decision

Go owns the commands, the schedule, the alert rules, the history and the delivery.

## Why

- Work that waits on several things at once is simple with goroutines, channels and contexts.
- It uses little memory while idle: **18 MB**, steady over one hour of `watch`, with under a second
  of processor time (nightsky's own calculations not included).
- The existing code was reused, not rewritten.

## Costs

- Two languages to install, test and know, and a contract between them.
- Go's usual advantage of a single file to install is lost, because nightsky is also needed.

For purely personal use, **Python alone would be simpler**. Go is here because the service part suits
it, its code already existed, and this project is also meant to show that kind of design.

## What would change it

If the contract changed so often that every feature touched both sides, the service should move to
Python.
