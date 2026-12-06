# Prior work: running GTA VI on GPUs without mesh shaders / barycentrics (survey, 2026-12-06)

Why: the GTX 1080 Ti (Pascal) has neither mesh shaders nor fragment barycentrics nor ray queries; the RX 5700 XT
(RDNA1) has no mesh shaders (RADV mesh on GFX10.1 hangs the GPU: tested 2026-12-06) and gets barycentrics only from
our patched RADV. This lists who already solved what, so larp ports proven designs instead of redoing them.

larp's base (57b0877 + 177 files) is in none of the 93 mirrored repos, and every fork's versions of the touched files
differ from larp's by 20k+ lines (draw.rs, pipeline/host.rs, indirect.rs, emit/{lower,mod,shader,host}.rs; measured
after victory->larp renames). Nothing cherry-picks: port by hand, following these designs.

| Source | What | Commits | Proven on |
|---|---|---|---|
| yoraudev/VIctory `gpu/mesh-emulation` (upstream; repo now HTTP 451, carried by kalinizer/victory-polaris) | Mesh stage -> `cs_6_6` writing packed vertices + primitives into a shared UAV, then a generated `vs_6_6` unpacking by `SV_VertexID`; culled primitives get a NaN position. Direct `DispatchMesh` chunked by `group_cap`; `ExecuteIndirect(MESH)` via a GPU prep pass that sums group counts and builds a slot map. Cache key VSH2 + mesh-emu converter key. | 9bfe067 (+ merges f1324e8, 7fe7d0e, d62ba28) | Polaris RX 560 XT (world geometry submitted, ~1k-4.5k draws/frame) |
| kalinizer/victory-polaris | Bounded indirect mesh draws, root-view sinks, global mesh pool (survives 16 GB) | 292648e | RX 560 XT |
| GabrieelDuart/GabeGTA6 | Own mesh-as-compute (translator + GPU, direct and indirect); **Pascal emulated barycentrics** for pixel programs drawn after emulated mesh (PS-matched passthrough VS supplies the corner attributes) | 55d34f3, a940c54, da2af1f | **GTX 1060 (Pascal), reaches the world** |
| bymsec/victory-rx580 | Ports of the above + wave64->wave32 lowering of emulated mesh on wave32 hosts (NVIDIA), wave-independent fast path, OOB primitive cull on wave32, 1D console mesh dispatch (X,0,0) -> (X,1,1) (fixed a "beach sand hole"), emulated mesh in the batched indirect clamp, zero-alloc binding arena | ba49f55, a77517c, 1dda3e0 (Pascal bary A/B, `VICTORY_PASCAL_BARY`), b8db406, 0ea0cd4, 3e1b520 | RX 580; GTX 1070 Ti tester |
| avivetech/Leonida, IAmNotSiob/leonida-ce, luizwidmer/palmetto (different codebase: Python translator + C++ runtime) | `--mesh-compute` (slot layout per workgroup, output address in push constants) and `--bary-fallback`; corpus facts: 9,282 mesh shaders, all 128x1x1 wave64, 128/128 outputs, no per-primitive attributes, no task shaders | docs/design.md | GTX 1060 (Pascal) |
| SSTGxf/ScarlettCompat | Rust `mesh-translator` (mesh_compute.rs, bary.rs) | - | - |
| Ray tracing off: kalinizer/victory-polaris `VICTORY_GI_STANDIN_SKIP=1` skips ScreenProbes ray/trace/temporal/filter passes (counter clears kept so indirect args stay initialised); `VICTORY_SKIP_PIPELINES=39f0e9aeb156a61c` (CS_ScreenProbes_ActivateRays) | | | |

Plan for larp: mesh emulation after yoraudev 9bfe067 (the original, cleanest; closest to larp of the candidates), with
rx580's fixes (1D dispatch, OOB cull, wave32 path) and GabeGTA6 da2af1f for Pascal barycentrics. RT off after
polaris's ScreenProbes skip. Develop and test on the 1080 Ti (a hang there does not take the display down).
