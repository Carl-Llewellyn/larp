#!/usr/bin/env python3
"""abcompare.py PATTERN [--base TEXT]: per-spot FPS of route runs grouped by their job's label, against a base.

PATTERN is an SQL LIKE pattern on the job label (e.g. 'vodka A/B:%'); --base is text in the base group's label
(default 'base'). Per spot and group: the median of each run's 5-second fps reports, their mean, and the change
against the base's mean. Then per run: status, shader cache misses / pipelines created without a blob (a measured
run must have 0 of both), where logged gap bridging (LARP_HEAP_GAP), and memory: the card's own memory in use as
the system counts it (median and max of the periodic reports), the host copies' largest size, and the streamer's
refusals at the end. Runs not finished yet are listed as such."""
import argparse, collections, re, sqlite3, statistics as st, sys
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parent))
from fork_compare import route, DB  # per-hold fps reports from a run's log

ANSI = re.compile(r"\x1b\[[0-9;]*m")
ap = argparse.ArgumentParser(); ap.add_argument("pattern"); ap.add_argument("--base", default="base")
a = ap.parse_args()
c = sqlite3.connect(DB)
rows = c.execute("""select r.id, j.id, json_extract(j.params,'$.label'), r.status, r.end_reason, r.log, j.status
                    from jobs j left join runs r on r.job_id = j.id
                    where json_extract(j.params,'$.label') like ? and j.kind = 'route' order by j.id""", (a.pattern,)).fetchall()
groups, notes, spots = collections.OrderedDict(), [], []
for run, job, label, status, end, log, jstatus in rows:
    if run is None or status == "running" or not log:
        notes.append(f"job {job} ({label}): {'running' if status == 'running' else jstatus}"); continue
    fps = {s: st.median(f for f, _ in v) for s, v in route(log).items() if v}
    for s in fps:
        if s not in spots: spots.append(s)
    groups.setdefault(label, []).append((run, fps))
    text = ANSI.sub("", Path(log).read_text(errors="replace"))
    cache = re.findall(r"shader_cache_misses[ =:]*(\d+)", text)
    blob = re.findall(r"created_without_blob[ =:]*(\d+)", text)
    bridged = re.findall(r"([\d.]+) gaps bridged, ([\d.]+) MB", text)
    b = f"; bridged {st.mean(float(x) for x, _ in bridged):.0f} gaps/frame, {st.mean(float(y) for _, y in bridged):.3f} MB/frame" if bridged else ""
    card = [int(x) for x in re.findall(r"the card's own in use (\d+) MB", text)]
    refused = re.findall(r"streamed memory: (\d+) refusals", text)
    copies = [float(x) for x in re.findall(r"host copies of title memory \d+ alive ([\d.]+) MB", text)]
    if card: b += f"; card memory in use median {st.median(card)} MB, max {max(card)} MB"
    if copies: b += f"; host copies max {max(copies):.0f} MB"
    if refused: b += f"; streamer refusals {int(refused[-1]):,}"
    ok = cache and blob and cache[-1] == "0" and blob[-1] == "0"
    notes.append(f"run {run} ({label}): {end}; misses {cache[-1] if cache else '?'}, without blob {blob[-1] if blob else '?'}"
                 f"{'' if ok else '  <-- NOT VALID for timing'}{b}")
base = next((g for g in groups if a.base in g), None)
w = max([len(g) for g in groups] + [10])
for s in spots:
    print(f"\n{s}")
    bm = st.mean(f[s] for _, f in groups[base] if s in f) if base else None
    for g, runs in groups.items():
        v = [f[s] for _, f in runs if s in f]
        if not v: continue
        m = st.mean(v); d = f"{100 * (m / bm - 1):+5.1f}%" if bm and g != base else "  base" if g == base else ""
        print(f"  {g:<{w}}  {m:5.1f} fps  {d}   runs: {', '.join(f'{x:.1f}' for x in v)}")
print("\nruns:"); [print("  " + n) for n in notes]
