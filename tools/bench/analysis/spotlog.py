#!/usr/bin/env python3
"""spotlog.py LOG [--top N]: per-spot results of a spots-route run, from its larp log alone (no bench.db).

Run the game with (before it starts):
    LARP_ROUTE=spots  LARP_ROUTE_SPOTS=<spots file>  LARP_ROUTE_SETTLE=4  LARP_CARD_TIMES=1  LARP_CARD_TIMES_TOP=5000
    LARP_RT_FALLBACK=1  LARP_MESH_HOIST=1
and load a save; the route starts once the player is in control, holds each spot, and logs.
Per spot: median and p90 of larp's 5-second fps reports, then the card's time a frame (means over the hold's
card-time windows): busy, idle between lists, the part of it behind a wait for the copy queue, the groups (mesh
emulation, draws, compute) and the heaviest single items (shader hashes). Self-contained: standard library only."""
import argparse, collections, re, statistics as st

ANSI = re.compile(r"\x1b\[[0-9;]*m")
REPORT = re.compile(r"([\d.]+) fps, ([\d.]+) ms/frame")
ENTRY = re.compile(r"(?:^|; )([^;]+?) (\d+\.\d+) \((\d+\.\d+), (\d+\.\d+)\)")
COPYQ = "between lists: a submission sent and not begun, behind a wait for the copy queue"

def card(line):
    head, _, rest = line.partition("(stretches a frame, the longest stretch in ms): ")
    g = re.search(r"graphics queue (\d+\.\d+) ms", head)
    return (float(g.group(1)) if g else 0.0), {m.group(1).strip(): float(m.group(2)) for m in ENTRY.finditer(rest)}

def pct(v, q):
    v = sorted(v); return v[min(len(v) - 1, int(q * len(v)))]

ap = argparse.ArgumentParser(); ap.add_argument("log"); ap.add_argument("--top", type=int, default=8)
a = ap.parse_args()
spots, cur = collections.OrderedDict(), None
for raw in open(a.log, errors="replace"):
    line = ANSI.sub("", raw)
    if "spots: holding " in line:
        cur = line.split("spots: holding ")[1].split()[0]; spots.setdefault(cur, ([], []))
    elif "hold done" in line:
        cur = None
    elif cur and "the card's time by what ran" in line:
        spots[cur][1].append(card(line))
    elif cur and (m := REPORT.search(line)):
        spots[cur][0].append(float(m.group(1)))
if not spots:
    raise SystemExit("no 'spots: holding' lines: was LARP_ROUTE=spots set and did the route reach the spots?")
for name, (fps, wins) in spots.items():
    print(f"== {name}: fps median {st.median(fps):.1f}  p90-low {pct(fps, 0.1):.1f}  ({len(fps)} reports)" if fps
          else f"== {name}: no fps reports")
    if not wins:
        continue
    n = len(wins); mean = lambda f: sum(f(w) for w in wins) / n
    items = collections.Counter()
    for _, e in wins:
        for k, v in e.items(): items[k] += v / n
    grp = lambda p: sum(v for k, v in items.items() if k.startswith(p))
    print(f"   card ms/frame: busy {mean(lambda w: w[0]) - items['between lists']:.1f}  idle {items['between lists']:.1f}"
          f" (copy-queue wait {items[COPYQ]:.1f})  mesh {grp('mesh '):.1f}  draws {grp('draws'):.1f}"
          f"  compute {grp('compute '):.1f}   [{n} windows]")
    for k, v in [(k, v) for k, v in items.most_common() if not k.startswith("between lists")][:a.top]:
        print(f"     {v:6.2f}  {k}")
