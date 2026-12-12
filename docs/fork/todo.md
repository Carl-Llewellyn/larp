# To do

The one list of open work. Newest facts win: when you finish an item, move it to **Done** with the run or commit
that shows it; when you find something, add it where it belongs with what is known and what would prove it.
The order is the user's call: **ask before starting anything not at the top of "Now"**. History and every past
finding: `docs/research/perf-plan.md`. Rules: `START-HERE.md` (data before changes).

Each item: **what**, *why*, the evidence so far, and the next step (a measurement, not a change, unless the data is
already in).

## Now

1. **1080 Ti stability: Xid 13 TEX LAYOUT in every build.** At native 1080p (runs 355-364, 2026-12-11): v131 crashed
   1 of 3, vodka-b 1 of 3 (that one a game null write, not Xid), the pack 3 of 3; with FSR at 0.4 the pack held all
   spots (run 348). Leaving out `0452fc2d2e2fc4c3,fc5e66f8f873d3bb` (the pack's Pascal hang pair) was on in all of
   them. Next: find which pipeline faults (a `diag` build with breadcrumbs/DRED on the 1080 Ti, the fault address
   against the pipeline in flight), and whether render size changes the rate (a few runs at 0.4 vs 1.0, same build).
   Background: `tools/linux/README.md` (the 1080 Ti section).
2. **vodka-b's long single frames** (0.7-2.7 s on the 5700 XT, runs 328-335; not on the 1080 Ti at ~9 fps). It is
   the faster build on two spots, so this decides whether it can replace v131-merge. Next: a Tracy run of vodka-b on
   the 5700 XT, find the frames over 500 ms and what the CPU threads were doing (deferred lists, heap gap bridging,
   or a pipeline compile). Then the same with `LARP_DEFER_LISTS=0` and `LARP_HEAP_GAP=0` to split the cause.
3. **Light flicker: vodka-b doesn't flicker, though `LARP_CLEAR_DROPPED_RT` is on there.** On imont / v131 the
   switch makes night lights flicker (shader 559d, a zeroed light shadow factor). Unexplained. Next: a night run of
   vodka-b with logging, checking whether the 559d pass is dropped and cleared at all there.
4. **Pack builds still compile pipelines during play** (meshemu converts new pipeline pairs live). Next: list which
   pipelines the pack makes in play that a preload did not, from the game data's full pipeline list.

## Next

- **Native vertex/compute instead of mesh emulation** (5700 XT and 1080 Ti; exe patching allowed). Mesh emulation
  costs 7.5-22 ms a frame on the 5700 XT. Plan step 1 first: measure where mesh time goes (the VS-mode runs
  203/205/223/225/231 were never written up). Plan and RE analysis: `~/git/larp/work/investigations/native-vertex-compute/README.md`.
- **Analyze `refs/gabztoo__LumeGX-RDNA1`** (an RX 5700 XT fork, shares larp history): list its commits not in
  v131-merge, pick the candidates, A/B each on the spots route.
- **Copy queue, option C**: measure how many of the 53-61 MB a frame are unchanged since last sent, per kind, and
  what checking costs (diagnostics only). Only then decide whether skipping unchanged bytes is worth building.
  (Option B, the 5700 XT on x16, gave +4-7%; the cards are back in their old slots since 2026-12-11.)
- **The remaining graphics idle**: the submitter waits at its in-flight limit (`wait: the line of flights`, run 271)
  during most GPU idle; plus 0.9-1.8 ms of cross-queue wake-up.
- **Split mesh emulation's time into expansion and raster** (the largest GPU item).
- **Does the Vulkan screenshot layer cost time?** It was on in 174 of 353 past runs (now off by default, 5f2dc99c).
  One A/B (`LARP_SNAPSHOTS=1` vs unset, same build) says whether older comparisons mixing the two hold.

## Upstream (each needs the user's yes before anything is pushed or posted)

- Pascal stack #4741-#4744 is still stacked on #4740's old head d0d643e: rebase awaits the user.
- Mesh hoist (#4742, B2): wanted upstream once confirmed on both Pascal and RDNA1. RDNA1: halved downtown GPU time.
  Pascal: A/B `LARP_MESH_HOIST=0` vs default on the 1080 Ti.
- Movrels chain (`LARP_MOVRELS_CHAIN`, 9068ffb7 + ac7620b4): avoids the NVIDIA Pascal compiler crash that upstream
  main, v1.3.1 and the pack all hit (proven offline 2026-12-11). Candidate PR.

## Later

- A long recorded drive, v1.3.1 against merge1209, for upstream's under-10 GB residency fix (#4650): 30 s holds
  never reach it.
- Two-card frame generation (the 5700 XT renders, the 1080 Ti generates in-between frames, like Lossless Scaling):
  first find out whether lsfg-vk can run on a second card under this setup.
- Old perf-plan items never done: `LARP_PATCH_CLZERO` / `LARP_PATCH_WAITS` (branch `perf/console-insn-patch`,
  ported, not built), CNF's 30 default-on switches one by one, a `WINE_MAP` port (only if profiles show mapping cost).
- Test `tools/linux/build-variant.sh` end to end (both the REF worktree path and the src path) when makwa is idle:
  the first test was stopped because the user was playing (worktree `larp-build/wt-doctest` left for it).
- Push v131-merge's local commits (bench hardware records, docs, screenshot layer off) to the fork.
- Delete the old `work/bin-*` builds listed in `branches.md` when root needs space (ask first).

## Done (newest first)

- 2026-12-11: docs reorganised: `docs/fork/` (this list, `START-HERE.md`, `branches.md`); `build-variant.sh`,
  `tools/fork-release/`, RGP helpers and `fork-gh-tend` brought into the repo.
- 2026-12-11: the bench records per run: slots and links, CPU and RAM speed, kernel, drivers, RADV build
  (3ee2ffb1); method, tools (59ab9f50); full environment and game settings (b2d45f1a). Screenshot layer off (5f2dc99c).
- 2026-12-11: 1080 Ti A/B at native 1080p, no upscaler, Series S: v131 = vodka-b (underpass 9.5 / 9.5 fps), no long
  frames on either; crash counts above.
- 2026-12-11: fork pre-release `vodka-1211-test1` (vodka-b + launcher defaults).
- 2026-12-11: `larp-gh-tend` on the web server: hourly stale / anti-malware / related-PRs chores for the fork.
- 2026-12-11: the flicker report to Imontlaji posted; `LARP_CLEAR_DROPPED_RT` off by default on v131-merge (97df8360).
- 2026-12-11: upstream #3169 (`LARP_PACK_COPIES`) A/B, runs 337-342: no effect on Wine/RADV; keep it off.
- 2026-12-10: vodka A/B (runs 328-335): vodka-a no effect; vodka-b +11% towers, +19% overpass, with long frames.
- 2026-12-10: the 5700 XT on x16 (option B): copy-queue wait -2-3.4 ms a frame, +4-7% fps (runs 308-315).
- 2026-12-10: mined `refs/skuza-oss__vodka` (became the vodka branches).
- 2026-12-10: release `perf-1210-test1` (v131-merge 4a21a6c3).
- Before: `docs/research/perf-plan.md`.
