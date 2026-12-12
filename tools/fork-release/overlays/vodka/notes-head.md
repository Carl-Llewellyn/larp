**Unofficial fork test build, not a LarpCity release.** Built from this fork's `release/vodka-1211` branch: [perf-1210-test1](../../releases/tag/perf-1210-test1) plus the optimisations [skuza-oss/vodka](https://github.com/skuza-oss/vodka) ships. The D3D12, DLSS and FSR files are LarpCity's own, unchanged, from its v1.3.1 rc.3 packages. Report problems here, not as LarpCity release bugs. The window title shows `LarpCity fork vodka-1211-test1`.

Tested on an RX 5700 XT (RDNA1) on Linux (Wine, RADV). Not tested on NVIDIA or on Windows by us.

### What it adds over perf-1210-test1
LarpCity pull requests that vodka ships, cherry-picked from their branches (all open upstream, except #3746, closed):
- #3859 and #3863 by JonasGMorsch: a lighter heap feed; draw lists translated on larp's own threads.
- #3746 and #4648 by shreezzz: pager refusal backoff; clzero zeroing loops patched on CPUs without CLZERO.
- #4037 and #4038 by ZerefDragnee1l: lock-free pipeline paths; parallel shader indexing.
- #4234 by sagita88123: pre-cast pipeline holds.
- #3118 by vanya890: frame-flip scratch reuse.
- #3635 by byburak3525: large detiles split into row bands.
- #1459 by eyyun: cached RTV/DSV descriptors, coalesced copies.

Also vodka-style gap bridging in the heap feed: gaps up to `heap_gap` bytes between a thread's copies go as one copy.

### Measured (RX 5700 XT, our fixed route of 4 places, 2 runs per arm, against perf/v131-merge code)
| Place | fps change | p99 frame time (ms) | worst 5 s p99 (ms) | longest frame (ms) |
|---|---|---|---|---|
| street | +1.1% | 87.5 vs 79.3 | 113.5 vs 104.8 | 141.9 vs 119.5 |
| towers | **+10.9%** | 55.4 vs 63.2 | 83.8 vs 93.3 | **1473.5** vs 98.6 |
| overpass | **+19.3%** | 72.2 vs 81.8 | **1879.6** vs 106.8 | **2664.7** vs 110.9 |
| underpass | -2.2% | 95.3 vs 70.9 | 122.3 vs 102.9 | **727.4** vs 128.4 |

- Gap bridging (2048 bytes) is where the fps gain comes from; the pull requests alone showed no clear fps change.
- **Known issue: hitches.** Every arm with the vodka changes, with deferred lists on or off, had single frames of 0.7–2.7 s that the base never had (its longest frame: 128 ms). Not yet traced to a cause. Set `defer_lists = off` and `heap_gap = 0` if you see hitches, and report them here.
- Not measured: `rt_fallback = no-bvh` against `on`.

### Settings
This release starts with these defaults. Each can be changed:

| Setting | Default | Values | What it does |
|---|---|---|---|
| `rt_fallback` | `no-bvh` | `off`, `on`, `no-bvh` | The game's own lighting without ray tracing; `no-bvh` also skips the BVH builds. `off` keeps ray-traced lighting. |
| `mesh_hoist` | `on` | `on`, `off` | Emulated mesh draws: a run's dispatches ahead of its draws, one wait. |
| `defer_lists` | `on` | `on`, `off`, `auto` | Draw lists translated on larp's own threads; `auto` tries both and keeps the faster. |
| `heap_gap` | `2048` | bytes, `0` = off | Gap bridging in the heap feed. |

- **Windows:** in `options.ini`. Series S mode (lighter, for 6–12 GB cards): start `series-s.cmd`.
- **Linux:** in `~/.config/larp/linux.env` as `LARP_RT_FALLBACK`, `LARP_MESH_HOIST` (`1`/`0`), `LARP_DEFER_LISTS` (`1`/`0`/`auto`) and `LARP_HEAP_GAP` (see `linux/config.example.env`). Series S mode: `./run.sh /path/to/game.exe -- --console series-s`.

### First start
The shader translator differs from LarpCity's, so shaders are translated again and pipelines rebuilt on the first start (slow, once).

### Files
| Zip | For |
|---|---|
| `larp-vodka-1211-test1-windows-FULL.zip` | Windows, first install |
| `larp-vodka-1211-test1-windows-UPDATE.zip` | Windows, over an existing v1.3.1 Larp folder (keeps your `options.ini`) |
| `larp-vodka-1211-test1-linux-FULL.zip` | Linux/Proton, first install |
| `larp-vodka-1211-test1-linux-UPDATE.zip` | Linux/Proton, over an existing v1.3.1 Larp folder |

SHA-256:
