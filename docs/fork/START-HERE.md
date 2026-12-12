# Start here: this fork, for people and agents

This is the Carl-Llewellyn/larp fork's working tree. Upstream is larpcity/larp: its `AGENTS.md` and `CONTRIBUTING.md`
are the rules for PRs and issues sent **there**. (Upstream's root `CLAUDE.md` only imports its `AGENTS.md`; ours is
`.claude/CLAUDE.md`. Fork-only files live in paths upstream doesn't have, `docs/fork/`, `tools/fork-*`, `tools/linux/`,
`tools/bench/`, so merging upstream doesn't conflict on them: keep it that way.) This page is everything else: what we are doing, on which machines,
on which branch, with which tools, and the rules of the house. Read it all once (10 minutes); after that, the
routing table below says where to go for each kind of task.

| File | What it is |
|---|---|
| **this page** | the rules, the machines, the routing table |
| [`branches.md`](branches.md) | which branch, worktree and `work/bin-*` build is which |
| [`todo.md`](todo.md) | **what is open, in order, and what is done**: the one list. Update it when you finish or find something |
| [`../profiling.md`](../profiling.md) | how to measure: the spots route, card times, Tracy, RGP, A/B, validity |
| [`../../tools/linux/README.md`](../../tools/linux/README.md) | Linux tooling: build, run, caches, perf/samply/gdb, the 1080 Ti's gaps |
| [`../../tools/bench/analysis/README.md`](../../tools/bench/analysis/README.md) | every analysis script: what it needs, what it says |
| [`../research/perf-plan.md`](../research/perf-plan.md) | history: every finding with the run behind it (read before re-measuring anything) |
| [`../../tools/fork-release/README.md`](../../tools/fork-release/README.md) | cutting a fork release on GitHub |

## The rules of the house

1. **Data before changes.** Never change code because something "should" help. State the theory, name the
   measurement that would prove it, run it, and change code only when the data points there. Then measure again
   against a clean baseline. Say "I think" until it is measured. (4675d91 was built on a guess and did nothing.)
2. **A measured run counts only if it is valid** (`docs/profiling.md` rules): it held its spots (`trackcheck.py`),
   it compiled nothing while measuring (cache counters at the end of the log), it ran at 1920x1080 on the bench
   monitor, and every run it is compared with had the same build kind, switches, slot and tools. The bench records
   all of that per run (`runs.hw`, `method`, `tools`, `env`, `settings`) and `abcompare.py` warns when arms differ.
   At least two runs per arm; a difference smaller than the run-to-run spread (about 0.5-1 fps) is not one.
3. **Nothing heavy on makwa while a bench job or a game runs** (the user may be playing): no builds, tests or game
   launches. Check both first: `bench.py status` and `pgrep -af "larp\.exe run"`.
   To play or test by hand, pause the bench (`./play.sh --pause-queue`, or `touch work/bench/pause`) and let it go
   after (`./play.sh --resume`). Never clear a pause the user may have set to play.
4. **Run inputs stay on makwa's root disk.** Builds, caches, data folders and anything a run reads never live on
   (or link to) the Kingston drive: it makes runs hitch. Kingston is for cargo target folders, worktrees, dumps,
   test prefixes and release staging. Root is small: when the bench holds for disk space, ask before deleting.
5. **Tests never use the game's Wine prefix.** Use `WINEPREFIX=/run/media/carl/Kingston/larp-build/wine-tests`
   (setup: `tools/linux/README.md`). A test wineserver in the game prefix silently shrinks the bench's monitor.
6. **Nothing game-derived under `src/`** (decompiles, dumps, captures, logs): they go in `~/git/larp/work/`.
7. **No AI attribution anywhere**: no `Co-Authored-By: Claude`, no "Generated with", in commits, PRs, issues or
   comments. Everything is posted as the user. Strip old trailers before pushing (`git log --format=%B` check).
8. **Public actions need the user's yes**: pushing, tags, releases, PRs, issue comments, upstream posts.
   Push over SSH: `git push git@github.com:Carl-Llewellyn/larp.git <branch>`. The fork's `main` mirrors upstream
   (fast-forward only); our work never lands on it.
9. **Builds to play are play builds** (`build-variant.sh play`, `./play.sh`), not raw `run.sh` lines with bench
   switches. A play build is not the binary the bench measured; say so when quoting numbers for it.
10. **Never inspect the IDA licence files** on dfo1.

## The machines

| Machine | What | How |
|---|---|---|
| **makwa** | The test PC: i7-5820K (overclocked, 4.6 GHz), 64 GB DDR4 at 2667, RX 5700 XT (RDNA1, 8 GB, drives the display, PCIe 3.0 **x8** root port 00:02.0), GTX 1080 Ti (Pascal, 11 GB, headless, **x16** root port 00:03.0). CachyOS, Hyprland. Builds, the bench, the game and the profilers all run here. | `ssh makwa`. Repo `~/git/larp/src`; runs and data `~/git/larp/work`; Kingston drive `/run/media/carl/Kingston` |
| **kermode** | The laptop the agent session runs on (a makwa GPU crash takes makwa's desktop down; the session survives). `~/git/larp` here is makwa's tree over sshfs. | Run anything that builds, touches the GPU, `sudo` or `journalctl` through `ssh makwa '...'` |
| **dfo1** | Reverse engineering: IDA (`ida-pool` container) and Ghidra (`ghidra-mcp`), one folder per title build | `tools/linux/re.sh` (see `tools/linux/README.md`) |
| **the web server** | Runs `larp-gh-tend` hourly for the fork's GitHub chores | `tools/fork-gh-tend/README.md`; address in the user's notes |

Slots matter: moving the 5700 XT from x8 to x16 alone gave +4-7% fps (runs 308-315). Every run records its slots;
runs before 2026-12-11 have them filled in from history, marked `inferred`.

## Which route to take

| I want to... | Do this | Read |
|---|---|---|
| know which branch to work on | `perf/v131-merge`, the base; branch new work from it | [`branches.md`](branches.md) |
| know what to work on | the top open item | [`todo.md`](todo.md) |
| build the src checkout | `tools/linux/build.sh release` (or `diag`, `tracy`) → `work/bin-release` | `tools/linux/README.md` |
| build another branch or commit, or keep a build | `tools/linux/build-variant.sh release vodkab perf/vodka-b` → `work/bin-release.vodkab` | header of the script |
| build to play (logging compiled out, fat LTO, haswell) | `tools/linux/build-variant.sh play <name> [REF]`, then `./play.sh --build play.<name>` from makwa's desktop | `./play.sh --help` |
| play, or let the user play | `~/git/larp/play.sh` (pauses the bench, fixes 1080p, handles caches and switches) | `./play.sh --help` |
| measure fps (one build, or an A/B) | `bench.py enqueue route` on the spots route, 2+ runs per arm, interleaved; then `abcompare.py 'label%' --base <arm>` | `profiling.md` §1, §4, §5 |
| see where GPU time goes, by kind (mesh emulation, draws, compute, idle) | a route run with `LARP_CARD_TIMES=1`; `spotlog.py <log>` or `holdslice.sh RUN` + `spotcard.py RUN` | `profiling.md` §1 (card times cost 6-8% fps: never in an fps run) |
| see the time of each shader | the same run with `LARP_CARD_TIMES_TOP=5000`: `spotlog.py <log> --top 40` ranks shader hashes per spot; `LARP_LEAVE_OUT=<hash>` measures what removing one is worth | `profiling.md` §1, §4 |
| split CPU vs GPU time, see what waits on what | a `tracy` build, `bench.py enqueue route ... --tracy`; `framereport.py` (frame table) and `cpusplit.py` (GPU, submit thread or title threads) | `profiling.md` §2 |
| profile the CPU across Wine, drivers and title code | `run.sh --perf` or `--samply`, then `symbolize.py` | `tools/linux/README.md` (Profiling) |
| look at one frame in detail on the 5700 XT (waves, registers, barriers, ISA) | `bench.py enqueue route ... --rgp-at 15` → `work/profiles/rgp-run<N>-<spot>.rgp`; open in Radeon GPU Profiler | `profiling.md` §3, and "RGP on makwa" below |
| debug a crash | `run.sh --gdb`; `LARP_D3D12_DRED=1` for device removals; 1080 Ti Xid 13: the leave-out pair first | `tools/linux/README.md` |
| work on the 1080 Ti | its gaps, switches and known crash | `tools/linux/README.md` (What makes the GTX 1080 Ti run) |
| translate one shader offline (compiler crashes) | `tools/linux/xlate-one.sh <larp.exe> <container>` | header of the script |
| cut a release on GitHub | `tools/fork-release/release.sh`, then (user's yes) `publish.sh` | `tools/fork-release/README.md` |
| send something upstream | upstream's `AGENTS.md` and `CONTRIBUTING.md`; the stack plan | `docs/upstream/pascal-prs.md` |
| look after the fork's issues and PRs | already automatic, hourly | `tools/fork-gh-tend/README.md` |
| study another fork | mirrored by `tools/linux/refs.sh` into `~/git/larp/refs/` | `branches.md` (Reference repos) |

## The bench in five lines

`tools/bench/bench.py` is a daemon (`systemctl --user status larp-bench`) running queued jobs one at a time from
the same save, recording everything in `~/git/larp/work/bench/bench.db` (SQLite: `jobs`, `runs`, `phases`,
`samples`, `notes`, `artifacts`). `bench.py status` shows the running job and the queue. Queue a run:
`bench.py enqueue route --gpu amd|nvidia --profile <kind.name> --env ... -- <run.sh args>`; label it
(`jobs.params.label`) so `abcompare.py` can group the arms. Edits to `bench.py` take effect after
`systemctl --user restart larp-bench` (only with the queue empty). Ready-made queue scripts from past A/Bs are in
`work/bench/*-chain.sh`: copy one rather than starting from nothing.

Every run records: slots and link widths, CPU top speed, RAM speed, kernel, drivers and the RADV build (`runs.hw`),
how it measured (`runs.method`), the profilers and instrumentation in use (`runs.tools`, also caught when started
by hand mid-run), the full environment the game started with (`runs.env`) and the game's `settings.ini`
(`runs.settings`).

## RGP on makwa

The Radeon Developer Tool Suite is in `~/opt/rdts/RadeonDeveloperToolSuite-*/` (start `RadeonGPUProfiler` there,
on makwa's desktop; the desktop is ours to rearrange: make RGP full screen). The bench's `--rgp-at S` triggers
RADV's own trace (`MESA_VK_TRACE=rgp`), no Developer Panel needed, and moves the `.rgp` to `work/profiles/`.
For an agent driving the GUI: `tools/linux/rgp/shot.sh OUT.png` screenshots the RGP window,
`rgp/click.sh X Y [OUT]` and `rgp/drag.sh X1 Y X2 [OUT]` click and drag inside it (window coordinates), then read
the screenshot. `tools/bench/analysis/rgp_queues.py FILE.rgp` reads queue timing without the GUI.
Use RGP to explain an item the card times ranked, never to rank (a traced frame runs about 2x slower, unevenly) and
never across queues.
