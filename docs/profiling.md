# Profiling larp: benches and how to read them

How we measure where a frame's time goes, and how to turn that into a change that is known to help. Everything
here has been used on an RX 5700 XT under Linux (RADV); the per-spot route and the log reader work on Windows too.

On makwa, the full map of tools, machines and rules is [`docs/fork/START-HERE.md`](fork/START-HERE.md).

## The rules

1. **One question per run.** A run that records something heavy (an RGP trace, Tracy, a diagnostics build) is not
   also an FPS measurement. Measure FPS in its own runs, with the same switches on every run you compare.
2. **A run counts only if it held its spots and compiled nothing while measuring.** The log's cache counters at
   the end must show no shader cache misses and no pipelines created without a cached blob. A run that compiled
   mid-hold stutters, so its numbers don't count. Run again once the cache is warm.
3. **At least two runs per build.** Run-to-run spread on the spots route is about 0.5-1 fps. A difference smaller
   than the spread between two runs of one build is not a difference.
4. **Rank with card times, explain with RGP, prove with an experiment.** Card times (below) say *where* the time
   goes. An RGP trace says *why* one item is slow. Only an A/B run (or a leave-out run) says what fixing it is
   *worth*. Don't change code on a ranking or a trace alone.
5. **Measurement switches cost time.** `LARP_CARD_TIMES=1` cost 6-8% FPS at every spot on an RX 5700 XT (RADV,
   two runs each way, the same build: street 13.0 vs 13.8 fps, towers 18.7 vs 20.1, overpass 12.3 vs 13.2,
   underpass 16.0 vs 17.0), and raised frame time from about 41 to 61-64 ms on an RTX 2060 SUPER
   ([#4172](https://github.com/larpcity/larp/issues/4172)). Compare runs only with the same switches, and leave it
   unset to measure normal FPS. An RGP-traced frame runs about 2x slower.

## 1. The spots route: FPS and GPU time per place (anyone)

Needs game build 1.0.2.1, a larp build with the route code (this fork, or a branch on it), and a save (we use one
from the start of the prison chapter). The route freezes the player at each place in turn, fixes the camera, holds
time at 12:00 with clear weather and police off, settles, then holds. Holds are timed on the game's own clock.

A spots file, one place a line, `name x y z|ground heading hold-seconds [pitch]`. Ours (busy downtown):

```
street     -1750 -750  ground 0 30
towers     -1000 -750  ground 0 30
overpass   -1500 -750  ground 0 30
underpass  -1750 -1250 ground 0 30
```

Set these before starting the game (Windows `cmd`: `set NAME=value` lines, then `larp.exe`; Linux: put
`NAME=value` pairs before `./play.sh`):

| Variable | Value | Why |
|---|---|---|
| `LARP_ROUTE` | `spots` | run the route |
| `LARP_ROUTE_SPOTS` | path to the spots file | the places |
| `LARP_ROUTE_SETTLE` | `4` | seconds to settle at each place before the hold |
| `LARP_CARD_TIMES` | `1` | GPU time by kind of work and by shader, in the log (leave unset for plain FPS runs) |
| `LARP_CARD_TIMES_TOP` | `5000` | list every kind, not only the heaviest 40 |
| `LARP_RT_FALLBACK` | `1` | the game's non-ray-traced lighting (what we bench with) |
| `LARP_MESH_HOIST` | `1` | the mesh-emulation hoist (on by default; set so runs are explicit) |

Load the save. The route starts about 15 s after the player is in control and logs as it goes. The story pulls
the player back to the prison at about 281 s of game time, so keep to four or five 30 s spots.

Read the log:

```sh
python3 tools/bench/analysis/spotlog.py <larp log> --top 15
```

Per spot: median FPS and the slowest 10% of larp's 5-second reports; the card's time a frame split into busy,
idle, the part of idle spent waiting for the copy queue, mesh emulation, draws and compute; and the heaviest
single items by shader hash (`mesh <hash>` is a mesh program's emulation, `draws: pixel <hash>` draws by their
pixel shader, `compute <hash>` a dispatch). Standard library only, no setup.

## 2. Tracy: the CPU and GPU on one timeline

Build with the `tracy` profile (`cargo build --profile tracy -p larp --features tracy`; Linux cross-build:
`tools/linux/build.sh tracy`). The client listens on 127.0.0.1:8086. Use the Tracy tools that match the client's
protocol: this tree's `tracy-client-sys` 0.30.1 works with Tracy v0.14.1's viewer and `tracy-capture`.

Run the route as above, then capture a hold:

```sh
tracy-capture -a 127.0.0.1 -o street.tracy -s 30
tracy-csvexport -u -p street.tracy > street.events.csv   # CPU zones
tracy-csvexport -g    street.tracy > street.gpu.csv      # GPU zones (card times)
tracy-csvexport -e    street.tracy > street.self.csv     # self times
python3 tools/bench/framereport.py street               # frame table + ranked cost table: street.items.csv
python3 tools/bench/cpusplit.py street                  # where the CPU side of a frame waits
```

`framereport.py` ranks GPU cost by render phase and shader hash; `cpusplit.py` says whether the frame waits on the
GPU, on the submission thread, or on the title's recording threads. The Tracy build is not the release build;
use it to see what overlaps what, not for FPS.

## 3. RGP: one frame in detail (AMD)

Linux (RADV): start the game with `MESA_VK_TRACE=rgp MESA_VK_TRACE_TRIGGER=/tmp/rgp-trigger`, and
`touch /tmp/rgp-trigger` at the moment to trace. The next frame is traced to `/tmp/<exe>_<date>.rgp`. Windows: the
Radeon Developer Panel's capture. Open the file in Radeon GPU Profiler.

Use it for the items the card times ranked highest: find the hash's events (*Most expensive events*, *Event
timing*), then its pipeline: wave occupancy, VGPR/SGPR counts, LDS, the ISA, and what each wave waited on. Barrier
and render-pass views show work cut into pieces.

What not to use it for: ranking (a traced frame runs about 2x slower, and not evenly: many small events stretch
more than a few big ones), and anything across queues. Its queue timing once said the copy queue never held up
graphics; GPU timestamps on both queues proved it did. If RGP's order of costs disagrees with the card times, the
card times are right, and the disagreement is a clue.

## 4. Proving a fix is worth building

- **Upper bound by leaving it out:** `LARP_LEAVE_OUT=<hash>[,<hash>...]` skips the pipelines that use those shader
  hashes (the same title hashes the card times print). The frame is wrong, so this is only a measurement: the
  most that making that work free could give. Small or zero means look elsewhere.
- **A/B with a switch:** new behaviour behind an environment switch, the same build run A B A B (switch off, on,
  off, on), every run valid by rule 2. Report per spot with both runs' numbers.
- **Then the change, then the same A/B again.** If it moved less than the spread, it didn't move.

## 5. Our bench on makwa (`tools/bench/bench.py`)

The daemon runs queued jobs one at a time, starting each from the same save, and records everything in
`work/bench/bench.db`. `bench.py status` shows the job running and the queue, and why it is held (paused, waiting
for disk space or a desktop session). Never build or run CPU-heavy work on makwa while a job runs.

```sh
python3 tools/bench/bench.py enqueue route --gpu amd --profile release.<name> --timeout 3600 \
  --env LARP_ROUTE=spots --env 'LARP_ROUTE_SPOTS=Z:\home\carl\git\larp\work\bench\spots-busy30.txt' \
  --env LARP_ROUTE_SETTLE=4 --env LARP_CARD_TIMES=1 --env LARP_CARD_TIMES_TOP=5000 \
  --env LARP_RT_FALLBACK=1 --env LARP_MESH_HOIST=1
#   --tracy          a tracy.<name> build: a Tracy capture per spot, exported, framereport run
#   --rgp-at 15      one RGP trace per spot, 15 s into its hold
python3 tools/bench/analysis/abcompare.py 'label%' --base <arm>   # A/B: per spot, per arm, validity, slot, tools
python3 tools/bench/analysis/fork_compare.py RUN...     # per-spot FPS and the cache counters (rule 2)
bash tools/bench/analysis/holdslice.sh RUN              # then the per-spot scripts in tools/bench/analysis/
```

Each run also records what it ran on and how: slots and link widths, CPU and RAM speeds, drivers and the RADV build
(`runs.hw`), the method (`runs.method`), profilers and instrumentation in use (`runs.tools`), the full environment
(`runs.env`) and the game's `settings.ini` (`runs.settings`); `abcompare.py` warns when compared runs differ in
any of slot, method or tools.

`tools/bench/analysis/README.md` lists every analysis script, what build and switches it needs, and what it says
(copy-queue stamps and the per-batch bandwidth fit need a diagnostics build). The findings so far, with the run
behind each, are in `docs/research/perf-plan.md` ("Start here").
