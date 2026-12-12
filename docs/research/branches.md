# Branches, builds and reference repos (2026-12-11)

Which line of work is where. Repo: makwa `~/git/larp/src` (remotes: `origin` = the Carl-Llewellyn/larp fork,
`upstream` = larpcity/larp). Builds are staged as `~/git/larp/work/bin-<profile>` and run with `./play.sh --build
<profile>` or the bench's `--profile`.

## Our branches

| Branch | What it is | Builds | On GitHub |
|---|---|---|---|
| `perf/v131-merge` | **The base: all new work branches from here.** Our perf work merged with upstream v1.3.1-linux-rc.3 (59c797fa). Mostly built and measured on the RX 5700 XT, but it also carries the Pascal / 1080 Ti work: mesh emulation and barycentrics (bab00b96), the movrels chain that avoids the NVIDIA compiler crash (9068ffb7, ac7620b4), NVIDIA known by name under DXVK (4106bfe1, 7ff9e455). Also Imontlaji's v131-rdna1-win fixes, Mrppkk's <=8 GB caps, xroneyaa's mesh barrier fixes. | `bin-v131test` (logging, 2b1089fb), `bin-play` | up to 4a21a6c3 (release `perf-1210-test1`); later commits local |
| `perf/v131-pack` | v131-merge + upstream #3169 (LARP_PACK_COPIES, off by default under Wine). | `bin-release.v131pack` | no |
| `perf/vodka-a` | v131-merge at a498171c + the 10 upstream PRs skuza-oss/vodka ships, cherry-picked from their PR branches (#3859 #3863 #3746 #4037 #4038 #4234 #3118 #3635 #4648 #1459). **Not** a merge of the vodka repo (its history is unrelated to ours). | `bin-release.vodkaa` | no |
| `perf/vodka-b` | vodka-a + our version of vodka's heap gap bridging (`LARP_HEAP_GAP`, default 2048). Lacks v131-merge's last 4 commits (so `LARP_CLEAR_DROPPED_RT` is still on by default). | `bin-release.vodkab`, `bin-play.vodkab` | no |
| `perf/vodka-b-pack` | vodka-b + CLEAR_DROPPED_RT off + #3169. | `bin-release.vodkabpack` | no |
| `release/vodka-1211` | vodka-b (attribution lines stripped) + Linux launcher defaults for the release. | release `vodka-1211-test1` | yes, with tag `vodka-1211-test1` |

Known issue on vodka (runs 328-335, 5700 XT): fps +11% towers / +19% overpass, but single frames of 0.7-2.7 s
that the base never had, in every vodka arm.

## The GTX 10 pack (1080 Ti): not one of our branches

- Upstream of it: [cicicitroen/pascal-gtx10](https://github.com/cicicitroen/pascal-gtx10), mirrored in
  `~/git/larp/refs/cicicitroen__pascal-gtx10`. A pack for upstream larp: its own larp changes (indirect-light
  stand-in, ray misses, mesh emulation hooks, the Pascal hang leave-outs in code) plus `meshemu`, a `d3d12.dll`
  proxy with its own mesh-shader converter.
- Our build of it: a detached worktree on the Kingston drive, `larp-build/packab/wt-pack` (not pushed). The pack's
  larp tree at c2ec437 imported as one commit (18b9b23c) over upstream c4af806c, plus three commits of ours:
  6d02a5af (the movrels chain port: without it the NVIDIA compiler crashes, as with the original pack),
  265569ec (bench plumbing + NVIDIA known by name), 119a5075 (the NVIDIA flag set outside a log line, so play
  builds have it).
- Builds: `bin-release.pack123mv` (bench, logging), `bin-play.pack` (play). `play.sh` spots a pack build by its
  `d3d12.dll` + `meshemu` and turns `--gtx10` on.
- The older fork-comparison build (`release.pascal1209`, pack c9ebe03 on larp 1.2.6-rc.1, bench plumbing on
  kermode `~/larp-build/forks/pascal-gtx10` branch `bench-plumbing`): see `fork-comparison.md`.

## Reference repos to learn from (not built)

Mirrored by `tools/linux/refs.sh` into `~/git/larp/refs/<owner>__<repo>` (list: `tools/linux/refs.txt`).

| Repo | Why | Status |
|---|---|---|
| skuza-oss/vodka | NVIDIA/Windows larp fork with CPU-side optimizations | mined: the `perf/vodka-*` branches |
| gabztoo/LumeGX-RDNA1 | larp fork aimed at the RX 5700 XT (RDNA1); shares larp's history, so commits can be compared and cherry-picked | cloned 2026-12-11 at 16bdc88 (v1.0.7); **not yet analyzed** |
| cicicitroen/pascal-gtx10 | the GTX 10 pack (above) | built and benchmarked |
| Fabrizio-Franco1405/vesper-rdna1 | Vesper + RDNA1 mesh emulation | benchmarked in `fork-comparison.md` |
