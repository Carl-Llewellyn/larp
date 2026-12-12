#!/usr/bin/env python3
"""abcompare.py PATTERN [--base TEXT]: route and flight runs grouped by their job's label, against a base.

PATTERN is an SQL LIKE pattern on the job label (e.g. 'vodka A/B:%'); --base is text in the base group's label
(default 'base'). A run's measured stretches are its spots' holds (LARP_ROUTE=spots) or the flight from its start
(LARP_ROUTE=downtown, job kind control). Per stretch and group, from larp's reports every ~5 s:
  fps       the median of the run's fps reports; the group's mean of those; change against the base's mean
  p99       frame pacing from "times between presents": the median over the stretch's windows of each window's
            99th percentile frame time (ms), and the worst window's p99 (a stutter shows here, not in fps)
  longest   the longest single frame time in the stretch (ms)
Then per run: how it ended, shader cache misses / pipelines without a blob (a measured run has 0 of both), the
monitor (a run whose swap chain was scaled to a monitor that is not 1920x1080 is not valid), gap bridging where
logged, card memory in use (median, max), host copies' largest size and the streamer's refusals.
Not valid runs are listed but left out of the tables. Runs not finished yet are listed as such."""
import argparse, collections, re, sqlite3, statistics as st
from pathlib import Path

DB = Path.home() / "git/larp/work/bench/bench.db"
ANSI = re.compile(r"\x1b\[[0-9;]*m")
FPS = re.compile(r"larp_gpu::host: ([\d.]+) fps, ([\d.]+) ms/frame")
PRESENT = re.compile(r"times between presents over (\d+) frames: shortest ([\d.]+) ms, median ([\d.]+), "
                     r"95th percentile ([\d.]+), 99th ([\d.]+), longest ([\d.]+)")

def stretches(log):
    """{stretch: {"fps": [...], "p99": [...], "longest": [...]}} and the log's text."""
    out, cur, text = {}, None, []
    for raw in open(log, errors="replace"):
        line = ANSI.sub("", raw); text.append(line)
        if "spots: holding " in line:
            cur = line.split("spots: holding ")[1].split()[0]
        elif "hold done" in line:
            cur = None
        elif "bench route: downtown: start" in line:
            cur = "flight"
        elif cur and (m := FPS.search(line)):
            out.setdefault(cur, collections.defaultdict(list))["fps"].append(float(m.group(1)))
        elif cur and (m := PRESENT.search(line)):
            d = out.setdefault(cur, collections.defaultdict(list))
            d["p99"].append(float(m.group(5))); d["longest"].append(float(m.group(6)))
    return out, "".join(text)

ap = argparse.ArgumentParser(); ap.add_argument("pattern"); ap.add_argument("--base", default="base")
a = ap.parse_args()
c = sqlite3.connect(DB)
rows = c.execute("""select r.id, j.id, json_extract(j.params,'$.label'), r.status, r.end_reason, r.log, j.status,
                    json_extract(r.hw,'$.slot'), json_extract(r.hw,'$.inferred'), r.method, r.tools
                    from jobs j left join runs r on r.job_id = j.id
                    where json_extract(j.params,'$.label') like ? and j.kind in ('route', 'control') order by j.id""",
                 (a.pattern,)).fetchall()
groups, notes, names, slots = collections.OrderedDict(), [], [], set()
methods, toolsets = set(), set()
for run, job, label, status, end, log, jstatus, slot, inferred, method, tools in rows:
    if run is None or status == "running" or not log or not Path(log).exists():
        notes.append(f"job {job} ({label}): {'running' if status == 'running' else jstatus}"); continue
    s, text = stretches(log)
    cache = re.findall(r"shader_cache_misses[ =:]*(\d+)", text)
    blob = re.findall(r"created_without_blob[ =:]*(\d+)", text)
    mon = re.findall(r"swap chain \d+x\d+ on a (\d+x\d+) monitor", text)
    why = []
    if status != "ok": why.append(f"{status}")
    if not (cache and blob and cache[-1] == "0" and blob[-1] == "0"): why.append("recompiled or no cache counters")
    if not mon or mon[0] != "1920x1080": why.append(f"monitor {mon[0] if mon else '?'}")
    if not s: why.append("no measured stretch")
    extra = ""
    if (b := re.findall(r"([\d.]+) gaps bridged, ([\d.]+) MB", text)):
        extra += f"; bridged {st.mean(float(x) for x, _ in b):.0f} gaps/frame, {st.mean(float(y) for _, y in b):.3f} MB/frame"
    card = [int(x) for x in re.findall(r"the card's own in use (\d+) MB", text)]
    copies = [float(x) for x in re.findall(r"host copies of title memory \d+ alive ([\d.]+) MB", text)]
    refused = re.findall(r"streamed memory: (\d+) refusals", text)
    if card: extra += f"; card memory median {st.median(card)} MB, max {max(card)} MB"
    if copies: extra += f"; host copies max {max(copies):.0f} MB"
    if refused: extra += f"; refusals {int(refused[-1]):,}"
    slot_txt = (slot or "not recorded") + (" (inferred)" if inferred else "")
    if not why: slots.add(slot); methods.add(method); toolsets.add(tools or "none")
    notes.append(f"run {run} ({label}): {end}; slot {slot_txt}; method {method or 'not recorded'}; tools {tools if tools else ('none' if method else 'not recorded')}; misses {cache[-1] if cache else '?'}, without blob {blob[-1] if blob else '?'}, "
                 f"monitor {mon[0] if mon else '?'}{extra}" + (f"  <-- NOT VALID: {', '.join(why)}" if why else ""))
    if why:
        continue
    for k in s:
        if k not in names: names.append(k)
    groups.setdefault(label, []).append((run, s))
base = next((g for g in groups if a.base in g), None)
w = max([len(g) for g in groups] + [10])
def stat(runs, k, key, f):
    v = [f(d[k][key]) for _, d in runs if k in d and d[k][key]]
    return v
for k in names:
    print(f"\n{k}" + ("" if k != "flight" else "  (from the flight's start to the run's end)"))
    print(f"  {'':<{w}}  {'fps':>5}  {'vs base':>7}   {'p99 ms':>6}  {'worst p99':>9}  {'longest':>7}   runs (fps / p99 median)")
    bm = st.mean(stat(groups[base], k, "fps", st.median)) if base and stat(groups[base], k, "fps", st.median) else None
    for g, runs in groups.items():
        fps = stat(runs, k, "fps", st.median)
        if not fps: continue
        p99 = stat(runs, k, "p99", st.median); worst = stat(runs, k, "p99", max); lng = stat(runs, k, "longest", max)
        m = st.mean(fps)
        d = "   base" if g == base else (f"{100 * (m / bm - 1):+6.1f}%" if bm else "")
        per = ", ".join(f"{f:.1f}/{p:.0f}" for f, p in zip(fps, p99)) if p99 else ", ".join(f"{f:.1f}" for f in fps)
        print(f"  {g:<{w}}  {m:5.1f}  {d:>7}   {st.mean(p99) if p99 else float('nan'):6.1f}  "
              f"{max(worst) if worst else float('nan'):9.1f}  {max(lng) if lng else float('nan'):7.1f}   {per}")
print("\nruns:"); [print("  " + n) for n in notes]
if len(slots) > 1:
    print(f"\nWARNING: the valid runs ran in different slots ({', '.join(sorted(str(x) for x in slots))}): "
          "slot bandwidth alone moved fps 4-7% on the 5700 XT, so these arms are not comparable as they are.")
if len(methods) > 1:
    print(f"\nWARNING: the valid runs measured in different ways ({'; '.join(sorted(str(x) for x in methods))}).")
if len(toolsets) > 1:
    print(f"\nWARNING: the valid runs ran with different profilers or instrumentation ({'; '.join(sorted(toolsets))}): "
          "each costs time, so their numbers are not comparable as they are.")
