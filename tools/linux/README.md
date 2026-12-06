# Linux tooling

larp is a Windows program (D3D12, Win32). On Linux it is cross-built with cargo-xwin and run under
Wine with vkd3d-proton (D3D12 → Vulkan) and DXVK's dxgi. Native Linux output is the long-term goal.
Profile first, then replace Wine-hosted pieces where the profiles show they cost something.

## Layout (`~/git/larp`)

| path | what |
|---|---|
| `src/` | this repository (git). Nothing game-derived may live here (`.larp-root`) |
| `release/` | the prebuilt package larp.zip came with; its runtime DLLs (SDL3, CRT, Agility SDK, DLSS, FSR) are linked into staged builds |
| `tools-src/` | dxc (Linux), vkd3d-proton 3.2, DXVK 3.2, Tracy 0.14.1 (built here) |
| `work/` | Wine prefix, `bin-<profile>/`, `cache/` (translated shaders), `data/` (saves), `logs/`, `profiles/`, `re/` |

## Everyday use

```sh
tools/linux/configure.sh /path/to/dump      # once: folder with game_scarlett_master.exe
tools/linux/build.sh release                # or diag | tracy | dev  -> work/bin-<profile>/
tools/linux/run.sh                          # Series X, 60 fps, RX 5700 XT; log work/logs/play.log
tools/linux/run.sh --gpu nvidia             # GTX 1080 Ti; ray tracing is off on both cards (LARP_HOST_RT=0)
LARP_LOG=debug tools/linux/run.sh --profile diag
```

`run.sh --help` lists every option. Any `LARP_*` variable in the environment is passed through.
The variables are documented in the source; `grep -rn LARP_ crates`.

## Profiling

| tool | how | what it shows |
|---|---|---|
| Tracy | `build.sh tracy`, `run.sh --tracy`, then `tracy.sh gui` (or `tracy.sh capture 30`) | larp's own zones, frame marks, plots; `LARP_TRACY_FINE=1` per-draw zones, `LARP_CARD_TIMES=1` GPU rows |
| perf | `run.sh --perf`, then `symbolize.py work/profiles/perf-*.data --folded out.folded` | CPU samples across larp, Wine, drivers *and title code*; title frames named from IDA |
| samply | `run.sh --samply`, then `samply load work/profiles/samply-*.json.gz` | the same samples in the Firefox Profiler; reads larp.pdb for larp's frames |
| GPU | `LARP_GPU_TIMING=1`, F9 overlay; `VKD3D_PROFILE`, RenderDoc (`renderdoccmd`) on the Vulkan side | per-pass GPU time |
| gdb | `run.sh --gdb`, then `gdb -ex 'target extended-remote :2345'` | debugger |

perf and attaching debuggers need (once per boot, or put the settings in `/etc/sysctl.d/`):

```sh
sudo sysctl -w kernel.yama.ptrace_scope=0 kernel.perf_event_paranoid=-1
```

## Reverse engineering (dfo1)

Only the title needs decompiling (larp is our source). `re.sh` keeps one folder per title build on dfo1
(`/home/carl/ida-share/larp/<sha12>`), IDA in the `ida-pool` container, Ghidra in `ghidra-mcp`.

```sh
tools/linux/re.sh push            # copy game_scarlett_master.exe
tools/linux/re.sh ida-analyse     # hours; re.sh status
tools/linux/re.sh ghidra-import
tools/linux/re.sh pull            # functions.tsv -> work/re/<id>/ (used by symbolize.py)
tools/linux/re.sh decomp 0x1234   # Hex-Rays via the daemon pool (RVA or EA)
```

## Target hardware (makwa)

RX 5700 XT (RDNA1, 8 GB, RADV) is the development card: native wave64 like the console, an open driver we can
patch, and it drives the display. The GTX 1080 Ti (Pascal, 11 GB, headless) is the comparison card and the one
free for driver experiments. Resizable BAR is on for the 5700 XT (8 GB BAR; BIOS: Boot → Above 4G Decoding, ASUS X99-A/USB 3.1 BIOS 4101). Neither has usable ray tracing or mesh shaders: larp's RT is off
(`LARP_HOST_RT=0`) and it falls back from mesh shaders. Use the Series S profile or a lower stream budget if 8 GB
is tight. Reasons: `docs/research/refs-pass1.md`.
