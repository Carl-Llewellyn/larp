# Performance plan (2026-12-08)

Order agreed with the user: lighting first (so we optimise the frame we keep), then before/after A/Bs of each
item below. Every number must come from a state-gated measurement (in world, compile queue empty, fixed spot);
see memory `profiling-know-game-state`.

## Where the frame goes (last runs, not yet state-gated)

- Run 164 (5700 XT, merged f1fc0ad): 12.6 fps, 79 ms/frame, "the card about 100% busy", the submitting thread
  waiting for the card ~15 ms a frame. Run 162 (1080 Ti) the same shape. **GPU-bound on both cards**: CPU work
  raises fps only once GPU time per frame comes down.
- Both runs still had 16-19k pipelines queued while "in game": not valid baselines.
- Run 164 counted ~107k console-instruction exceptions a second (16.7M total, 19 GB zeroed by `clzero` loops).
- Run 164 (AMD) logged 3,010 vkd3d-proton "Invalidating descriptor heap due to meta command" warnings.

## Measurement first

`bench.py` job kind `measure`: wait for in-world ticks, compile queue empty, a fixed save spot (position via
`larp_game::hooks::Hooks::focus`); then 60 s of frame time, card busy %, per-program card time
(`LARP_CARD_TIMES=1`) and per-thread CPU (perf). Anything else ends the run as invalid.

## Items, in order

| # | Item | Where it is | Expected | Status |
|---|---|---|---|---|
| 1 | `LARP_RT_FALLBACK` (title's own non-RT lighting) | branch `lighting/rt-fallback` d7d9863 | visual; `no-bvh` also saves BVH work | user A/B in progress |
| 2 | `LARP_PATCH_CLZERO` / `LARP_PATCH_WAITS` | branch `perf/console-insn-patch` ca99ac7, from larp-dilih via `gimmzy_fork` | CPU: removes the exception storm | ported, not built; A/B `report` vs `1` |
| 3 | Mesh emulation fast paths: mesh shader run as the vertex shader when threads share nothing; "corner" path (one draw per mesh dispatch, indirect records converted on the GPU) | `refs/cicicitroen__pascal-gtx10` (meshemu, `docs/DESIGN.md`) | GPU: meshemu measured emulation at 31-44% of GPU time; +23% from corner path | the biggest GPU lever on both cards (RDNA1 emulates too) |
| 4 | Top GPU programs by card time | from the first `measure` runs | GPU | after baselines |
| 5 | `target-cpu=haswell` + fat LTO build profile | not in larp | CPU ~+4.6% (foxhound, Windows) | easy |
| 6 | AMD descriptor-heap invalidation by meta commands | vkd3d-proton | AMD CPU/GPU | investigate |
| 7 | CNF's default-on switches (30) | `refs/Oryx89__cnf` | unmeasured by its authors | measure one by one, later |
| 8 | `WINE_MAP` port | `refs-pass1.md` | CPU, large | only if perf shows mapping changes on top |

Already done: RAM at 2666 MT/s (was 2133), CPU governor/AMD power profile set by the bench, mimalloc,
retired objects off the main threads, core placement. Noted for later (user's decision): `mitigations=off`.

Correctness items found alongside (not perf): Darner's particle soft-edge fix (VIctory e29391f; check upstream),
the two 1080 Ti Xid 13 hashes (`tools/linux/README.md`).

## Mesh fast path: feasibility (2026-12-08)

Our emulation (`crates/larp-gpu/src/mesh_emu.rs`, `crates/larp-shader/src/emit/mesh_emu.rs`): per mesh draw a
`cs_6_6` writes indices, vertices and per-primitive values to a buffer, a barrier, then an unpack `vs_6_6` reads
them by `SV_VertexID`. Same three dependent steps meshemu measured at 31-44% of GPU time on a GTX 1080.

Survey of our translations (work/cache/shaders, 93,590 mesh-stage entries = programs x binding variants; random
600 disassembled with dxc): 599 are `cs_6_6` with **no groupshared memory and no barrier**; all use wave ops.
Of 150 broken down: 148 use only `WaveReadLaneFirst` (the translator's scalar registers, uniform per group),
2 add `WaveActiveBallot` + one `WaveActiveOp`.

So meshemu's condition holds for nearly all programs. Plan, in two steps, each measured with `measure`:
1. **VS mode (meshemu v7)**: the compute pass writes only index words (vertex math dead, removed by the
   compiler); the vertex shader is the mesh program itself, run for vertex `t` of group `G` from
   `SV_VertexID = G * max_vertices + t`, `WaveReadLaneFirst(x)` lowered to `x` (uniform per group, and a
   vertex wave mixes groups). Removes the vertex write + read back. Per program: fall back to today's path if
   it has groupshared/barriers or ballot-class wave ops, or its outputs do not link.
2. **Corner mode**: no compute pass; `DrawInstanced(3 * max_primitives, groups)`, each invocation runs the
   program as lane `p` (index outputs only) then as lane `v` (vertex outputs only). One step per mesh dispatch;
   repeats vertex math per corner, so measure against step 1.
Check first: each program writes only vertex `t` / primitive `t` from thread `t` (store addresses).

## Progress (2026-12-08, later)

- **Repeatable runs**: `LARP_ROUTE=spots` + the control gate (game natives: gameplay camera, faded in, no loading
  screen, no switch, 5 s; verified by frames per gate change). Bench holds A until then (skips cutscenes).
  Busy spots chosen from surveys (runs 179/181/182, frames in work/bench/cap-*): work/bench/spots-busy.txt
  (street, towers, overpass, underpass downtown). Each: 20 s settle, 40 s hold (measured), 10 s fixed walk.
- **GPU split (5700 XT, run of 2026-12-07 with LARP_CARD_TIMES)**: graphics queue 80 ms/frame; emulated mesh
  expansion compute 31 ms (39%) in ~3,900 dispatches/frame averaging 8 us (overhead-bound: each did COMMON
  transitions = ALL_COMMANDS drains in vkd3d-proton); other draws 33 ms; compute 9 ms.
- **`LARP_MESH_RING=1`** (branch perf/mesh-ring): per-list output slices, enhanced global barriers compute->vertex
  only. A/B jobs 194-197.
- CPU (1080 Ti run, perf): title-main ~83% busy incl. ~20% larp audio decode; vkd3d_queue 30% in clock_gettime
  (NVIDIA spin); NVIDIA loader thread recompiles pipelines created "with blob" (150 s for 32k). GPU-bound overall.
- Tools: tools/bench/cpuprof.py (perf by function: game via IDA list, larp via PDB), cardtimes.py, survey.py.

### A/B results, 5700 XT, busy spots (street / towers / overpass / underpass, mean fps over 40 s holds)

| arm | runs | street | towers | overpass | underpass |
|---|---|---|---|---|---|
| baseline (gate2) | 183, 185 | 6.40, 6.60 | 7.75, 7.85 | 4.95, 4.95 | 7.74, 8.27 |
| LARP_MESH_RING=3 (shared buffer, stage barriers only) | 187 | 6.67 | 7.52 | 4.92 | 8.48 |
| LARP_MESH_RING=1, 16 MiB per list | 189 | 5.45 | 7.34 | 4.40 | 6.81 |
| LARP_COPY_QUEUE=compute | 190 | 5.45 | 7.20 | 4.72 | 7.86 |
| LARP_COPY_QUEUE=direct | 191 | 6.35 | 7.43 | 4.82 | 7.77 |

- Narrower barriers around the emulated mesh expansion change nothing (mode 3 = baseline): the 23-26 ms of mesh
  time is the expansion work and the ~3,900 dispatches themselves, not the ALL_COMMANDS drains. Next lever there is
  fewer, larger dispatches (batch draws sharing a pipeline) or a cheaper expansion shader.
- Per-list output slices are slower (more VRAM, cache misses); at 256 MiB per list they exhausted the 8 GB card
  and Hyprland aborted (runs 184/186/188). Ring modes stay off; branch perf/mesh-ring kept for reference only.
- Moving the layer's copies off SDMA does not recover the ~6 ms/frame of graphics idle behind copy waits.
- Card zone "mesh <hash>" is the expansion **compute** step alone (bound as compute, named by its pipeline); the
  expansion draw is marked by its targets and sits in "draws". So ~23 ms/frame is ~3,900 dispatches at a per-dispatch
  floor (most < 10 us: launch + the compute<->draw wait each needs), independent of barrier kind. The cure is fewer
  dispatches: run consecutive mesh draws' compute steps back to back behind one barrier (needs the compute steps'
  bindings captured per draw and their inputs unchanged by the draws they are moved ahead of), or the VS fast path
  for mesh shaders whose outputs are per-vertex only (no compute step at all).
- `RADV_PERFTEST=pswave32` is **not usable**: the loading screen renders as white smears (run 192, frame 4096 vs run
  191). The translated pixel shaders assume 64-lane waves, as the compute ones do (cswave32). Dropped.
- 1080 Ti run 193 (route spots + walk, VKD3D_CONFIG=breadcrumbs): Xid 13 TEX LAYOUT again at 05:48:17, about 20 s into
  the first spot's hold, then VK_ERROR_DEVICE_LOST. vkd3d-proton printed **no breadcrumb dump** (no
  `breadcrumb_tracer` lines) on NVIDIA 580; the shader is still unnamed. Next: larp's own DRED-style notes
  (diagnostics `note_op` with device-removed data on) or `LARP_LEAVE_OUT` bisection by pipeline at the street spot.

## Progress (2026-12-09): mesh emulation runs, regions, hoist

What the per-dispatch floor above was, and its cure (5700 XT, RADV, Mesa 26.3.1):

- **Diagnosis (RGP, run 259 overpass trace):** in the main pass, wave occupancy is near 0% while the timeline is packed
  with small events: about 10,000 emulated mesh draws a frame, each expansion dispatch -> barrier -> raster draw.
  The command processor runs them in order, so every draw paid its expansion's whole launch/run/finish latency
  (mean wave 4.5 us). RGP puts barriers at 0.32% of the frame with zero drain: the cost is the chain, not the
  barrier kind (as LARP_MESH_RING=3 already showed). Each dispatch also ended the render pass: RGP's
  render-target view shows about 11,000 compute passes a frame, cutting up the compressed 1280x720 G-buffer.
- Card-time timestamps (LARP_CARD_TIMES) do not distort this. RADV writes them as bottom-of-pipe EOP events with no
  wait (`radv_CmdWriteTimestamp2`; `radv_flush_before_timestamp_write` is set only for Unreal Engine titles).
- **Runs are long:** rebuilt per host list from the prison in-control ops dump, single-record indirect mesh draws
  come in back-to-back groups averaging 18 draws, 76% of draws in groups of 33 or more. Only state setters lie
  between them.
- **`LARP_MESH_RUNS` + `LARP_MESH_REGIONS`** (785aa01): one prep pass a run, and each dispatch its own part of the
  output (region table), so dispatch i+1 no longer waits for draw i. Prison replay c0-1: 84.7 -> 67.3 ms.
- **`LARP_MESH_HOIST`** (1eb50cb): at a run's second draw the title list is split (as at a memory wait, `list.rs`
  `split_for_mesh`). The host list so far stays open and takes the run's later dispatches; the new one takes the
  draws, behind one wait at its start. The run's end closes the list before. Upload blocks keep a copy per host
  list. All three are on by default.
- An upper bound that skipped the dispatch->draw wait (run 260) is **not usable**: the draws read the output before
  it was written, the frame turned to streaks, and the rest of the frame lost its work (ordinary draws -43%).

| AMD, LARP_CARD_TIMES, Tracy | before | hoist | |
|---|---|---|---|
| prison replay c0 (runs 256 -> 261) | 67.3 ms (GPU 58.7) | 41.4 ms (GPU 32.2) | frames match at c1 |
| street (259 -> 262) | GPU 134 ms, mesh 52 | GPU 82 ms, mesh 31 | 6.8 -> 10.0 fps |
| towers | GPU 97, mesh 39 | GPU 57, mesh 19 | 9.2 -> 10.0 fps (CPU-bound) |
| overpass | GPU 147, mesh 70 | GPU 85, mesh 38 | 6.2 -> 7.5 fps |
| underpass | GPU 98, mesh 39 | GPU 42, mesh 15 | 9.1 -> 20.5 fps |

Run 259 (before) was on regions2 (785aa01), not the older baseline. Frames match at every spot. Ordinary draws also
got cheaper (overpass 45 -> 25 ms) once the G-buffer pass stopped being split.

- **The CPU is now the limit downtown:** GPU busy is 54-77% of the frame, and towers sits at about 100 ms with 57 ms of
  GPU work. Next: the CPU side from run 262's Tracy captures, including whether hoisting's extra host lists cost CPU.
- Phase 36 compute (prison RGP's top item) is prison-only: 0 at all four downtown spots.
- Not yet measured on the 1080 Ti (Pascal also emulates mesh shaders: `mesh shaders supported=false`). The plan is an
  A/B of `LARP_MESH_HOIST=0` against the default on the same build.
- Bench: a spots route with `--tracy` takes a Tracy capture per spot (`tracy-run<N>-<spot>.*`, with frame reports), and
  with `--rgp-at S` one RGP trace per spot, S seconds into its hold (40f3749).

### Upload sharing and per-list bind state (4675d91, run 263): no gain

The hoist (run 262) raised the CPU side downtown: per-list submit steps 2 to 15-37 us, lists 200 to 310-450 a frame,
copies 0.3 to 7-12 MB a frame. 4675d91 made the split lists share upload-block copies and keep their own bind state.
Run 263 (`bin-tracy.hoist2`, same route and settings as 262) changed none of those figures: steps per list, lists a
frame and copies stayed the same, so upload blocks are not what the steps are, and the cause is still unmeasured
(the Tracy build does not split steps by source; a diagnostics build's `StepFrom` counters do). Frames match 262 at
every spot (screenshots). Frame time moved by more than the change can explain (underpass GPU busy 42 to 65 ms), so
two route runs of one build are needed to know the run-to-run spread before small changes are judged.

Per-spot CPU split, any run: `tools/bench/cpusplit.py work/profiles/tracy-run<N>-<spot> ...`

### Correction, and the cause found: tables rebuilt at every split (78de72f, run 269)

Run 263 above is void: a cargo build of a PR worktree ran through it (notes in bench.db). A clean repeat of its build
(run 268) is within 4% of run 262 at every spot, so 4675d91 changed nothing and route runs are repeatable when the
machine is quiet. A diagnostics run of it (267, `safecopy` step lines) put the hoist's added steps in one source:
fills for constant views in descriptor tables, 24,000-43,000 a frame (6.5-11.5 MB). A table stands only in its own
part of the title's list and host list, and each split changed both, so every table was rebuilt after every split.
78de72f keeps the part across a split and lets a table built in either list of a split stand in both.

| spot (ms) | frame 268 | frame 269 | GPU 268 | GPU 269 | gap 268 | gap 269 | steps/list |
|---|---|---|---|---|---|---|---|
| street | 95.4 | 89.1 | 78.3 | 76.8 | 17.5 | 12.5 | 27 -> 0.9 us |
| towers | 101.0 | 66.3 | 58.1 | 56.5 | 43.2 | 10.1 | 31 -> 1.0 us |
| overpass | 129.6 | 95.9 | 86.5 | 81.3 | 44.6 | 14.8 | 37 -> 1.0 us |

Copies are back to 0.2-0.3 MB a frame. Frames match 268 at each spot (screenshots). The underpass hold of 268 and 269
is not of the underpass: the story pulls the player back to the prison at about game frame 5300 (route track,
`trackcheck.py`; bench.py now names such spots in the run's end reason).
