#!/usr/bin/env python3
"""Why one run is faster than another: the medians of larp's per-frame reports over each run's in_game
window (from the bench DB's phases), side by side.

    tools/bench/compare.py RUN [RUN ...]

Only lines logged while the run was in_game count (never the menu or loading). Groups:
  frame      what the host report says a frame took, and how much of it larp spent preparing
  card       whether the card was the bottleneck: idle ms (nothing of ours queued), idle behind our
             submitting thread, the submitting thread waiting for the card
  bus        bytes over PCIe a frame: copy-queue feeds, heap feeds, scratch kept on the card or not
  settles    synchronisation stalls (title memory read back, waits)
"""
import datetime as dt
import re
import sqlite3
import statistics
import sys
from pathlib import Path

DB = Path.home() / "git/larp/work/bench/bench.db"
ANSI = re.compile(r"\x1b\[[0-9;]*m")
TS = re.compile(r"^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d+)Z")
NUM = r"([\d.]+)"

# (group, name, line regex with one capture)
METRICS = [
    ("frame", "fps", rf"{NUM} fps, [\d.]+ ms/frame"),
    ("frame", "ms/frame", rf"[\d.]+ fps, {NUM} ms/frame"),
    ("frame", "ms preparing (CPU)", rf"ms/frame \({NUM} ms preparing"),
    ("frame", "draws/frame", rf"{NUM} draws/frame"),
    ("frame", "dropped draws/frame", rf"dropped per frame: {NUM} without a host pipeline"),
    ("frame", "indirect executions/frame", rf"{NUM} indirect executions"),
    ("card", "card idle ms (nothing queued)", rf"the card's clock per frame: nothing of ours queued {NUM} ms"),
    ("card", "card busy %", rf"the card about {NUM}% busy"),
    ("card", "card idle behind submit thread ms", rf"{NUM} ms of that while the submitting thread was working"),
    ("card", "submit thread waiting for card ms", rf"the submitting thread stood waiting for the card {NUM} ms"),
    ("bus", "copy queue: fed heap MB", rf"copies sent \(MB\) of the fed graphics heap [\d.]+ \({NUM}\)"),
    ("bus", "copy queue: buffer objects MB", rf"of buffer objects [\d.]+ \({NUM}\)"),
    ("bus", "copy queue: taken buffers MB", rf"of taken buffers [\d.]+ \({NUM}\)"),
    ("bus", "heapfeed: cache write-backs MB", rf"copies queued \(MB\) at cache write-backs [\d.]+ \({NUM}\)"),
    ("bus", "list scratch on card MB (total)", rf"list scratch \d+ chunks {NUM} MB"),
    ("bus", "list scratch chunks on card (total)", rf"list scratch {NUM} chunks"),
    ("settles", "settles/frame", rf"submissions sent ahead per frame: [\d.]+ in {NUM} settles"),
    ("settles", "ms waiting for card in settles", rf"settles, {NUM} ms waiting for the card in them"),
    ("settles", "title-memory-read settles/frame", rf"settles for title memory read per frame \(with the relay\): {NUM},"),
]
COMPILED = [(g, n, re.compile(r)) for g, n, r in METRICS]


def window(c, run):
    row = c.execute("select log, started, kind from runs where id=?", (run,)).fetchone()
    if not row:
        sys.exit(f"no run {run}")
    log, started, _ = row
    phases = c.execute("select t, phase from phases where run_id=? order by t", (run,)).fetchall()
    spans, begin = [], None
    for t, ph in phases:
        if ph == "in_game" and begin is None:
            begin = started + t
        elif ph != "in_game" and ph not in ("goal", "input") and begin is not None:
            spans.append((begin, started + t)); begin = None
    if begin is not None:
        spans.append((begin, float("inf")))
    return Path(log), spans


def collect(run):
    c = sqlite3.connect(DB)
    log, spans = window(c, run)
    gpu = (c.execute("select s.gpu from runs r join setups s on s.id=r.setup_id where r.id=?", (run,)).fetchone() or ["?"])[0]
    values = {n: [] for _, n, _ in COMPILED}
    if not spans:
        return gpu, values, 0.0
    with open(log, errors="replace") as f:
        for line in f:
            line = ANSI.sub("", line)
            m = TS.match(line)
            if not m:
                continue
            t = dt.datetime.fromisoformat(m.group(1)).replace(tzinfo=dt.timezone.utc).timestamp()
            if not any(a <= t < b for a, b in spans):
                continue
            for _, n, rx in COMPILED:
                if mm := rx.search(line):
                    values[n].append(float(mm.group(1)))
    seconds = sum(min(b, 1e18) - a for a, b in spans if b != float("inf"))
    return gpu, values, seconds


def main():
    runs = [int(a) for a in sys.argv[1:]]
    if not runs:
        sys.exit(__doc__)
    data = [collect(r) for r in runs]
    width = 38
    print(f"{'':{width}}" + "".join(f"{'run ' + str(r):>14}" for r in runs))
    print(f"{'card':{width}}" + "".join(f"{g:>14}" for g, _, _ in data))
    print(f"{'in_game seconds':{width}}" + "".join(f"{s:>14.0f}" for _, _, s in data))
    group = None
    for g, n, _ in COMPILED:
        if g != group:
            print(f"-- {g}"); group = g
        cells = []
        for _, values, _ in data:
            v = values[n]
            cells.append(f"{statistics.median(v):>14.2f}" if v else f"{'-':>14}")
        print(f"{n:{width}}" + "".join(cells))
    print("medians over larp's reports logged in_game; '-' = not reported in that window")


if __name__ == "__main__":
    main()
