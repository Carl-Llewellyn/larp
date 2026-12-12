# Branches, builds and reference repos

Which line of work is where (checked from git on 2026-12-11). Repo: makwa `~/git/larp/src`; remotes `origin` =
the Carl-Llewellyn/larp fork, `upstream` = larpcity/larp. Builds are staged as `~/git/larp/work/bin-<kind>.<name>`
(`tools/linux/build-variant.sh`) and run with `./play.sh --build <kind>.<name>` or the bench's `--profile`. Each
folder's `BUILD.txt` says what it was built from. **Update this page when you add a branch or keep a build.**

## Our branches

| Branch | What it is | Worktree | Builds | On GitHub |
|---|---|---|---|---|
| **`perf/v131-merge`** | **The base: all new work branches from here** (user decision, 2026-12-09). Our perf work merged with upstream v1.3.1-linux-rc.3 (59c797fa). Mostly built and measured on the RX 5700 XT, but it also carries the Pascal / 1080 Ti work: mesh emulation and barycentrics (bab00b96), the movrels chain that avoids the NVIDIA compiler crash (9068ffb7, ac7620b4), NVIDIA known by name under DXVK (4106bfe1, 7ff9e455). Also Imontlaji's v131-rdna1-win fixes, Mrppkk's <=8 GB caps, xroneyaa's mesh barrier fixes. `LARP_CLEAR_DROPPED_RT` off by default (97df8360: it made night lights flicker). | `src` (the main checkout) | `bin-v131test` (2b1089fb, logging), `bin-v131diag` | up to 4a21a6c3 (release `perf-1210-test1`); later commits local |
| `perf/v131-pack` | v131-merge + upstream #3169 (`LARP_PACK_COPIES`, off by default under Wine; measured: no effect on Wine/RADV) | `wt-v131-pack` | `bin-release.v131pack` | no |
| `perf/vodka-a` | v131-merge at a498171c + the 10 upstream PRs skuza-oss/vodka ships, cherry-picked from their PR branches (#3859 #3863 #3746 #4037 #4038 #4234 #3118 #3635 #4648 #1459). **Not** a merge of the vodka repo (its history is unrelated to ours). Measured: no clear effect. | `wt-vodka-a` | `bin-release.vodkaa` | no |
| `perf/vodka-b` | vodka-a + our version of vodka's heap gap bridging (`LARP_HEAP_GAP`, default 2048). 5700 XT: +11% towers, +19% overpass, but single frames of 0.7-2.7 s the base never had. 1080 Ti: a tie with v131. Lacks v131-merge's last commits (`LARP_CLEAR_DROPPED_RT` still on by default). **The one the user plays.** | (`wt-vodka-b` is on `release/vodka-1211`) | `bin-release.vodkab`, `bin-play.vodkab` | no |
| `perf/vodka-b-pack` | vodka-b + CLEAR_DROPPED_RT off + #3169 | `wt-vodka-b-pack` | `bin-release.vodkabpack` | no |
| `release/vodka-1211` | vodka-b (attribution lines stripped) + Linux and Windows launcher defaults for the release | `wt-vodka-b` | release `vodka-1211-test1` | yes, tag `vodka-1211-test1` (pre-release) |

### Upstream PR branches (larpcity/larp#417, the Pascal stack)

Cut from the fork's `main` (an upstream commit), one change each: `pascal/barycentric-fallback` (#4740, `pr-a`),
`pascal/mesh-emulation` (#4741, `pr-b`), `pascal/mesh-emulation-batching` (#4742, the mesh hoist, `pr-b2`),
`pascal/wave32-nvidia` (#4743, `pr-c`), `pascal/startup-fallback` (#4744, `pr-d`). Plan and state:
`docs/upstream/pascal-prs.md`. `fix/dxvk-nvidia-not-amd` (`pr-wt`) is NVIDIA-by-name for upstream.

### Old branches (history only: don't build on them)

`master`, `master-premerge`, `ping-pong`, `bisect-*`, `try-uaf`, `test/417-fallbacks`, and the `perf/*` lines
from before the v1.3.1 merge: `perf/bench-route`, `perf/console-insn-patch`, `perf/control-gate`,
`perf/haswell-build`, `perf/lowtide-mem`, `perf/merge-upstream-1208`, `perf/mesh-fast`, `perf/mesh-ring`,
`perf/mesh-vs`, `perf/pad-record`, `perf/upstream-merge-1209`, `lighting/rt-fallback`. Their work that mattered is
in `perf/v131-merge`; their results are in `docs/research/perf-plan.md`. `backup/*` branches are safety copies
from history rewrites (attribution stripping): never push them.

## The GTX 10 pack (1080 Ti): not one of our branches

- Upstream of it: [cicicitroen/pascal-gtx10](https://github.com/cicicitroen/pascal-gtx10), mirrored in
  `~/git/larp/refs/cicicitroen__pascal-gtx10`. A pack for upstream larp: its own larp changes (indirect-light
  stand-in, ray misses, mesh emulation hooks, the Pascal hang leave-outs in code) plus `meshemu`, a `d3d12.dll`
  proxy with its own mesh-shader converter.
- Our build of it: a detached worktree on the Kingston drive, `larp-build/packab/wt-pack` (no branch, not pushed).
  The pack's larp tree at c2ec437 imported as one commit (18b9b23c) over upstream c4af806c, plus three commits of
  ours: 6d02a5af (the movrels chain port: without it the NVIDIA compiler crashes, as with the original pack),
  265569ec (bench plumbing + NVIDIA known by name), 119a5075 (the NVIDIA flag set outside a log line, so play
  builds have it).
- Builds: `bin-release.pack123mv` (bench, logging), `bin-play.pack` (play). `play.sh` spots a pack build by its
  `d3d12.dll` + `meshemu` and turns `--gtx10` on. Its switches: `LARP_RT_MISS`, async mesh, ambient, the adapter
  and `AGILITY=""`; it lacks our `LARP_RT_FALLBACK`, `LARP_MESH_HOIST` and `LARP_CLEAR_DROPPED_RT`.
- 1080 Ti, native 1080p (2026-12-11): crashed in 3 of 3 runs (Xid 13), though it held all spots with FSR at 0.4.
- The older fork-comparison build (`release.pascal1209`, pack c9ebe03 on larp 1.2.6-rc.1, bench plumbing on
  kermode `~/larp-build/forks/pascal-gtx10` branch `bench-plumbing`): see `docs/research/fork-comparison.md`.

## Builds in `work/`

| Build | From | Use |
|---|---|---|
| `bin-v131test` | perf/v131-merge 2b1089fb, release, logging | the v131 arm of A/Bs (both cards) |
| `bin-v131diag` | perf/v131-merge 2b1089fb, diag | 1080 Ti shader traces |
| `bin-release.vodkaa`, `.vodkab`, `.vodkabpack`, `.v131pack` | their branches (above) | A/B arms |
| `bin-play.vodkab` | perf/vodka-b | the user's play build |
| `bin-release.pack123mv`, `bin-play.pack` | the GTX 10 pack (above) | 1080 Ti A/B arm, play |
| `bin-release.imont`, `bin-diag.imont`, `bin-tracy.imont`, `bin-play.imont` | Imontlaji's v131-rdna1-win 9b83c4d on our 51dc5df | the imont comparison (its fixes are in v131-merge now) |
| `bin-packab.*`, `bin-movrels`, `bin-at.3a274a5a` | 2026-12-11 compile-crash tests | done; delete when space is needed (ask) |
| `bin-release.merge1209`, `.premerge1209`, `.v131` (a14bda4f), `.pascal1209`, `.pascaldiag1209`, `.pascalplain1209`, `.vesper1209` | 2026-12-09 fork comparison and merge A/B | history; delete when space is needed (ask) |
| `bin-release`, `bin-diag`, `bin-tracy`, `bin-play` | whatever `build.sh` / `build-play.sh` last built from `src` (now old: merge1208, 2ff73b07) | scratch: rebuilt freely, never quote as a named arm |

## Reference repos to learn from (not built)

Mirrored by `tools/linux/refs.sh` into `~/git/larp/refs/<owner>__<repo>` (list: `tools/linux/refs.txt`).

| Repo | Why | Status |
|---|---|---|
| skuza-oss/vodka | NVIDIA/Windows larp fork with CPU-side optimizations | mined: the `perf/vodka-*` branches |
| gabztoo/LumeGX-RDNA1 | larp fork aimed at the RX 5700 XT (RDNA1); shares larp's history, so commits can be compared and cherry-picked | cloned 2026-12-11 at 16bdc88 (v1.0.7); **not yet analyzed** (`todo.md`) |
| cicicitroen/pascal-gtx10 | the GTX 10 pack (above) | built and benchmarked |
| Fabrizio-Franco1405/vesper-rdna1 | Vesper + RDNA1 mesh emulation | benchmarked in `docs/research/fork-comparison.md` |
