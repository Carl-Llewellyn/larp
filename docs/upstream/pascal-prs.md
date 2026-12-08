# Getting Pascal (and RDNA 1) support into upstream larp

Local planning note for `larpcity/larp`, never sent upstream. Updated 2026-12-08.

## Where things stand

| What | Where | State |
|---|---|---|
| Fork | `Carl-Llewellyn/larp` (remote `origin`; `upstream` = larpcity/larp) | made 2026-12-08 |
| PR #3541: NVIDIA card that DXVK reports as AMD is not AMD | branch `fix/dxvk-nvidia-not-amd`, worktree `../pr-wt` | open; one outside AI review said "approve" (not a maintainer); CI not yet approved for a first-time contributor |
| Issue #417: mesh-shader fallback | our plan and evidence posted as [comment 7510136117](https://github.com/larpcity/larp/issues/417#issuecomment-7510136117) | waiting for a maintainer (`vanya890` set the bar: one GPU family, one bounded mesh-shader class, visual parity tests against the native path) |
| PR A: barycentric fallback | branch `pascal/barycentric-fallback` (`b97762d`), pushed to the fork, worktree `../pr-a`; details in [pr-a-barycentric-fallback.md](pr-a-barycentric-fallback.md) | built and tested; **not opened** (waiting on #417 and the 5700 XT stock-Mesa runs) |
| Related | #2943 (RX 5700 XT, no geometry), #1791 (no-RT fallback lighting), #1300 / #1129 / #539 (Pascal refusals, closed) | |
| Competing | PR #3198: documents RDNA 1 as unsupported and widens exit 78 to missing shader capabilities | ours would supersede it; say so in each PR |

Upstream's bar (`AGENTS.md`, PR template), which applies to every PR below:
- a linked issue (#417);
- one focused change;
- a regression test;
- before/after evidence for shader and GPU PRs;
- impact on both 32-lane NVIDIA and 64-lane AMD shaders;
- no new `LARP_*` switches without a plan to make them default or remove them;
- every new `crates/larp-shader/src/` module listed in `larp_shader::sources()`. We had missed this for `bary_gs.rs` and `mesh_emu.rs`; fixed on master in 4036f2f.

## The PRs, in order

Each one is cut from `upstream/main` on its own branch, then merged into our `master`. Commits carry no trailers.

### A. Barycentric fallback for title vertex+pixel pipelines

**Done 2026-12-08, not opened**: see [pr-a-barycentric-fallback.md](pr-a-barycentric-fallback.md).
Found while building it:
- Upstream's startup check (#2761, `require_shader_caps`) exits when mesh shaders are missing, so **A alone lets no
  card start upstream**. A now stops counting emulated barycentrics as missing; B is still needed for Pascal.
- Upstream's own `larp-shader` GPU tests fail 7 times on the 1080 Ti on unmodified `main` (d16/normalized buffer
  formats, `v_perm` indexed reads). Not ours; candidates for C or an upstream bug report.

- **Fixes:** the ~1,272 VS+PS pipelines Pascal refuses with `E_INVALIDARG` (the reports in #417 and #1300). On RDNA 1 under Windows this is #2126.
- **From:**
  - `951bcc8`: all of `emit/bary_gs.rs`.
  - `2bf0adf`: only the barycentric part. Pixel shaders read `LARPBARY`/`LARPV1_`/`LARPV2_` instead of `SV_Barycentrics`, and the cache key includes the emulation flag.
- **Untangle first:** `bary_gs.rs` uses `mesh_emu::psv_input_interps`. Move that helper into `bary_gs.rs` (or a small shared module) so A doesn't carry mesh emulation.
- **Gate:** `D3D12_FEATURE_DATA_D3D12_OPTIONS3.BarycentricsSupported == false` turns it on. Keep `LARP_EMULATE_BARYCENTRICS=0/1` only as a documented debug override, or drop it.
- **Cache impact:** FULL, because it touches `larp-shader`. Show that a host with barycentrics translates byte-identically: hash the `larp translate` output with the fallback off, before vs after.
- **Evidence:**
  - Refusal counts before and after on the 1080 Ti, and on the 5700 XT with stock Mesa (`LARP_SYSTEM_MESA=1`; bench jobs 175–177).
  - Frame snapshots at the bench spot.
  - DXIL validator clean.
  - Unit tests for the geometry-stage builder (signature linkage, vertex order).

### B. Mesh-shader emulation prototype (the maintainer's milestone)
- **Fixes:** the world geometry drawn by mesh pipelines on cards without mesh shaders.
- **From:** the rest of `2bf0adf`:
  - `emit/mesh_emu.rs`, the compute rewrite in `lower.rs`, and the generated unpack vertex shader;
  - `larp-gpu/src/mesh_emu.rs` (buffers);
  - in `draw.rs`, direct and indirect mesh dispatch (prep pass, slot map);
  - in `pipeline/host.rs`, the emulated pipeline pair.
  
  Also restore `code_bytes` or switch to upstream's borrowed `dxil()` slices; the 2026-12-08 merge hit this.
- **Licence note for the PR:** ported from yoraudev/VIctory `9bfe067`, carried by kalinizer/victory-polaris. Both are GPL-3.0, the same as larp.
- **Scope, as the maintainer asked:** one GPU family (Pascal, NVIDIA 580 driver) and one bounded mesh-shader class. Pick the class that covers most of the world (terrain or the main object class), and drop the rest of the mesh pipelines as today rather than shipping everything at once. The rest of the classes go in follow-ups.
- **Parity tests (the hard part; we have no mesh-capable card):**
  1. Unit level: run the translated mesh program both natively (DXIL `ms_6_5`) and as `cs` + unpack, on lavapipe or WARP, and compare the vertex and index output. Check first whether lavapipe's `VK_EXT_mesh_shader` is good enough for vkd3d-proton.
  2. Frame level: ask an #417 participant with an RTX or RDNA 2+ card to run the bench spot with `LARP_MESH_EMULATION=1` against native and post diffs. DIDI9178 offered a Pascal box; the native side needs someone else.
- **Evidence:** before/after frames on the 1080 Ti, refusal counts, and the GPU time emulation costs (cardzones). Expect reviewers to ask about the performance cost; meshemu measured 31–44% of GPU time for this approach.

### C. Wave64 code on 32-lane hosts (NVIDIA)
- **From:**
  - the f16 partial-wave sum in `2bf0adf`;
  - `c5d00f6` + `53771c4`: the linear `v_movrels` chain, on by default on NVIDIA, because the tree form crashed NVIDIA's compiler. That default depends on detecting NVIDIA by name, so it needs #3541's helper merged first.
- **Not included:** lane pairs (`daa2e32`, `3020ab5`). They're opt-in and unmeasured; keep them local until an A/B shows a gain.
- **Evidence:** the compiler crash (driver log or `nvdriver` RE note in `docs/research/nvdriver-1080ti.md`), and that the AMD 64-lane DXIL is unchanged.

### D. Fall back instead of refusing at startup, plus docs
- `require_shader_caps` (upstream; it exits with code 78 on Pascal) becomes a warning that names the fallbacks in use.
- Docs: drop the GTX 10 / RX 5000 entries from "not supported" in `troubleshooting-and-crashes.md` and `faq.md`; list the fallback gates in `environment-variables.md`.
- Supersedes #3198's RDNA 1 wording.

### Later, separate tracks (not part of getting Pascal in)
- Lighting without RT (#1791): `RT_MISS`, the three skipped RT-reading programs, `ambient.rs`. Helps every card without RT.
- Mesh speed: the vertex-shader and corner paths (meshemu `DESIGN.md`, cicicitroen `meshemu.rs`).

## Open now, or wait for #417?

Do the work now; open the PRs in stages:

1. **Now:** build branches A, B and C from `upstream/main`, with their tests and evidence. That's most of the effort (untangling `2bf0adf`, keeping up with upstream drift, the stock-Mesa runs), and none of it waits on a reply.
2. **Open A once its evidence is in,** even without a reply on #417. It's linked to the issue, self-contained, fixes most of the Pascal refusals, and doesn't depend on the mesh design question. If the maintainer has replied, follow their order instead.
3. **Hold B until a maintainer answers #417.** They set specific scope rules, and a prototype that misses them gets parked.
4. **Open C after A,** and after #3541 merges (it needs that detection). D goes last.

Why not open all four now: `AGENTS.md` has reviewers handle related PRs as a group and park the extras. Four PRs at once on one issue from a new contributor looks like a bundle. A, B and C also touch the same files (`emit/mod.rs`, `pipeline/host.rs`, `shader_cache.rs`), so each merge would force rebases of the others.

## Each PR, step by step
1. Make the branch from `upstream/main` in its own worktree. Keep `master` untouched.
2. Cherry-pick the relevant hunks, stripping message trailers, then trim to the one change.
3. `cargo xwin test --workspace` under Wine (a scratch `WINEPREFIX`). On makwa, the `larp-shader` lib tests abort when they open the `nvgpu`-restricted 1080 Ti nodes; run them as the `nvgpu` group via `tools/linux/nvidia.sh run`, or say so in the PR.
4. `cargo xwin check --workspace --features diagnostics` and `cargo xwin build --release -p larp`.
5. Bench evidence on both cards from that exact build: refusals (`refusals.py`), in-game medians (`compare.py`), and snapshots.
6. Fill in the PR template honestly; leave unticked any box we didn't run.
7. Merge the branch into `master`, so we run what we propose.
