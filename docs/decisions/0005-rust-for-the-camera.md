# 5. Rust, planned for the camera

Date: 2026-12-31. Status: planned. **There is no Rust in this repository yet.**

## Context

The next phase is to detect meteors and satellites in live video. That means examining every frame
without falling behind, for a whole night, perhaps on a small computer such as a Raspberry Pi.

## Decision

The detector will be a separate Rust program that prints one JSON line per detection. Lynceus will
start it when the sky is dark and treat its detections like any other alert.

## Why

- It is the only part where speed and steady timing matter. Rust has no garbage collector pauses and
  controls memory precisely.
- As a separate process, a camera or driver failure does not stop the alerts.

## Costs

- A third language to build and maintain.
- More effort than Python with OpenCV, which could be enough.

## What would change it

A measurement. With a real camera, the first step is a prototype on real footage. If Python with
OpenCV keeps up on the target computer, Rust is not needed and this decision should be reversed.
