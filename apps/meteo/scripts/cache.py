#!/usr/bin/env python3
"""Summarises the app's settings file (read on stdin): saved places, and for
each cached forecast when it was fetched and what it said."""
import datetime
import json
import sys


def value(raw):
    # QSettings writes strings with quotes as a quoted, backslash-escaped value.
    return json.loads(raw) if raw.startswith('"') else raw


fields = {}
for line in sys.stdin.read().splitlines():
    key, sep, raw = line.partition("=")
    if sep:
        fields[key] = value(raw)

print("current:", fields.get("current", "0"))
for place in json.loads(fields.get("places") or "[]"):
    print("place:", place["name"], place["lat"], place["lon"])
for key, entry in json.loads(fields.get("cache") or "{}").items():
    at = datetime.datetime.fromtimestamp(entry["at"] / 1000)
    cur = entry["data"]["current"]
    print(f"cache {key}: fetched {at:%Y-%m-%d %H:%M:%S}, {cur['temperature_2m']} C, code {cur['weather_code']}")
