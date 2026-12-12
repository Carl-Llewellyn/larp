UNOFFICIAL FORK TEST BUILD - not a LarpCity release
===================================================
This build comes from the Carl-Llewellyn/larp fork, not from LarpCity. Report problems with it on the fork
(https://github.com/Carl-Llewellyn/larp/issues), not as LarpCity release bugs.

Source:  https://github.com/Carl-Llewellyn/larp  tag @TAG@ (commit @COMMIT@, branch @BRANCH@)
Base:    the fork's perf-1210-test1 (LarpCity v1.3.1-linux-rc.3 + mesh hoist + RDNA1 fixes + profiling tools).
         The D3D12, DLSS and FSR files are LarpCity's own, unchanged, from its v1.3.1-@FLAVOR@-rc.3 FULL package.
         bin\larp.exe and bin\shader-replace\ are built from the source above; on Windows, bin\launch.ps1 and
         options.ini are LarpCity's with this release's switches added.
Tested:  RX 5700 XT (RDNA1) on Linux (Wine, RADV). Not tested on NVIDIA or on Windows by us.

What it adds over perf-1210-test1:
- Optimisations that skuza-oss/vodka ships, taken from their LarpCity pull requests (open, except #3746, closed): a lighter heap feed (#3859),
  draw lists translated on larp's own threads (#3863), pager backoff (#3746), lock-free pipeline paths (#4037),
  parallel shader indexing (#4038), pre-cast pipeline holds (#4234), frame-flip scratch reuse (#3118), banded large
  detiles (#3635), clzero patching on CPUs without it (#4648), cached RTV/DSV descriptors (#1459).
- vodka-style gap bridging in the heap feed (heap_gap).

Its switches, with this release's defaults (on our RX 5700 XT these ran best):
  rt_fallback = no-bvh   the game's own lighting without ray tracing, and no BVH builds (off keeps ray tracing)
  mesh_hoist  = on       emulated mesh draws: a run's dispatches ahead of its draws
  defer_lists = on       draw lists translated on larp's own threads (off, on, auto)
  heap_gap    = 2048     bytes; 0 turns gap bridging off
  Windows: change them in options.ini (or as LARP_RT_FALLBACK, LARP_MESH_HOIST, LARP_DEFER_LISTS, LARP_HEAP_GAP in
           user.env). Series S mode (lighter, for 6-12 GB cards): start series-s.cmd.
  Linux:   set LARP_RT_FALLBACK, LARP_MESH_HOIST (1/0), LARP_DEFER_LISTS (1/0/auto), LARP_HEAP_GAP in
           ~/.config/larp/linux.env (see linux/config.example.env). Series S mode:
           ./run.sh /path/to/game.exe -- --console series-s

First start: the shader translator differs from LarpCity's, so shaders are translated again and pipelines rebuilt
(slow, once). Use a new folder or expect your cache to be refreshed.
