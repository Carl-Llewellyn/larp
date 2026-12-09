# RADV patches for RDNA 1 (RX 5000), Mesa 26.3.1

These are the patched RADV builds behind my RX 5700 XT numbers in [larpcity/larp#417](https://github.com/larpcity/larp/issues/417). They're for Linux/Proton only, and they're not needed with larp's barycentric fallback.

**Mesa version:** all three apply to Mesa 26.3.1 (tag `mesa-26.3.1`, checked with `git apply --check`).

**Licence:** they only change RADV and common AMD compiler files, which are MIT-licensed (`SPDX-License-Identifier: MIT`). The patches are offered under the same MIT terms, and every Mesa copyright notice stays as it is. The CU-mode patch comes from another project; see its entry.

| Patch | What it does | Status |
|---|---|---|
| `mesa-26.3.1-larp-rdna1-barycentrics.patch` | Turns on `VK_KHR_fragment_shader_barycentric` on GFX10 (RDNA 1); upstream RADV only turns it on from GFX10.3. | Used for my RDNA 1 runs. |
| `mesa-26.3.1-larp-rdna1-cu-mode.patch` | `RADV_VICTORY_CU_MODE`: certain compute shaders run in CU mode instead of WGP mode. | Used for my RDNA 1 runs, with `RADV_VICTORY_CU_MODE=1`. |
| `mesa-26.3.1-larp-rdna1-mesh.patch` | Both of the above, plus `VK_EXT_mesh_shader` (mesh only, no task shaders) on GFX10. | Experimental. Used for one run, which lost the device. |

## barycentrics

GFX10 can't tell which vertex is the provoking one, so upstream RADV doesn't turn the extension on below GFX10.3. The patch turns it on for GFX10 anyway:
- The weights are the hardware's own: (1-i-j, i, j), with P0 the provoking vertex.
- Per-vertex ("strict") inputs read the parameter cache without `ROTATE_PC_PTR`, which is a GFX10.3-only field.

That's the vertex order larp's translator assumes. Without it, larp refuses about 1,250 graphics pipelines on RDNA 1. larp's own barycentric fallback (`LARP_EMULATE_BARYCENTRICS`, on by itself where the driver has none) does the same job without this patch: on stock Mesa it ran at the same frame rate in my runs.

## cu-mode

Taken unchanged from [LloydNicholson/VIctory-Linux](https://github.com/LloydNicholson/VIctory-Linux) (`d462420`, `scripts/linux/mesa/radv-cu-mode.patch.txt`, written for Mesa 26.2.6) and rebased onto 26.3.1. It's a workaround, not a RADV fix:
- With `RADV_VICTORY_CU_MODE=1`, compute shaders that sync storage memory at a workgroup barrier run in CU mode, so a workgroup's waves stay on one CU. The translated console shaders then run in the wave order the console gives (without it, the face network reads stale values and jaws go slack).
- `=2` puts every compute shader in CU mode.
- Unset or `0` changes nothing.

Licence caveat: VIctory-Linux is a GPL-3.0 repository, so I take this file's licence to be that one. Treat it as GPL-3.0 unless its author says otherwise.

## mesh (experimental)

This is the barycentrics and CU-mode patches plus mesh shaders without task shaders on GFX10:
- Mesh shaders run on NGG with GS fast launch turned off, which hangs on GFX10. `RADV_LARP_MESH_FAST_LAUNCH=1` turns fast launch back on, to experiment.
- The workgroup index is read from the primitive-id VGPR.
- Indirect mesh draws go through `DRAW_INDIRECT_MULTI`. That supports 1D dispatches only.
- A mesh subgroup with no primitives uses the fully-culled workaround.
- Per-primitive attributes are not supported.
- `RADV_LARP_MESH=0` turns the mesh part off.

D3D12 only sees the mesh shaders through a vkd3d-proton build that reports mesh shader tier 1 without amplification shaders. That's a separate local change, not published here. Without it, larp uses its mesh emulation (`LARP_MESH_EMULATION`) as on any GPU without mesh shaders.

Honest status: only one in-game run used this build, and it lost the device (`VK_ERROR_DEVICE_LOST`) partway through. None of my published numbers use it.

## Building

Only RADV is needed. This is how my builds were configured; the `-march=haswell` flags are for my CPU, so drop or change them.

```sh
git clone --depth 1 --branch mesa-26.3.1 https://gitlab.freedesktop.org/mesa/mesa.git mesa-26.3.1
cd mesa-26.3.1
git apply ../mesa-26.3.1-larp-rdna1-barycentrics.patch ../mesa-26.3.1-larp-rdna1-cu-mode.patch
#   (or, instead: git apply ../mesa-26.3.1-larp-rdna1-mesh.patch)
meson setup build-larp --prefix="$PWD/../mesa-larp" --buildtype=release -Db_ndebug=true \
  -Dvulkan-drivers=amd -Dgallium-drivers= -Dplatforms=x11,wayland -Dllvm=disabled -Dvideo-codecs= \
  -Dglx=disabled -Degl=disabled -Dgbm=disabled -Dopengl=false -Dgles1=disabled -Dgles2=disabled \
  -Dvulkan-layers= -Dtools= -Dbuild-tests=false
ninja -C build-larp install
```

The mesh build used the same options, with its own build folder and `--prefix=…/mesa-larp-mesh`.

## Using it with larp

The build is picked through the Vulkan loader. Nothing is installed system-wide:

```sh
export VK_DRIVER_FILES="$PWD/../mesa-larp/share/vulkan/icd.d/radeon_icd.x86_64.json"
export RADV_VICTORY_CU_MODE=1
# then start larp under Wine/Proton as usual
```

My local launcher (`tools/linux/run.sh`, not on this branch) does the same for `--gpu amd`:
- `VK_DRIVER_FILES` points at `mesa-larp` unless `LARP_SYSTEM_MESA=1`;
- `LARP_MESA_ICD=<path to an icd json>` picks another build, such as `mesa-larp-mesh`;
- `RADV_VICTORY_CU_MODE` defaults to `1`.

Mesa's shader cache is per driver build, so the first run with a new build compiles again.
