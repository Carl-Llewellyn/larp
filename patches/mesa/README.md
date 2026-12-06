# Mesa patches for makwa (RX 5700 XT, RDNA1 / GFX10.1)

Private, local builds only; never sent upstream (Mesa's own policy for AI-written changes applies to them).

`mesa-26.3.1-larp-rdna1-barycentrics.patch`, on tag `mesa-26.3.1`:
- RADV advertises `VK_KHR_fragment_shader_barycentric` on GFX10 too. Upstream gates it on GFX10.3 because
  GFX10 cannot tell which vertex is provoking, so it cannot put the weights in the spec's order.
- On GFX10 the weights are the hardware's own (1-i-j, i, j) with P0 the provoking vertex, and per-vertex
  ("strict") inputs read the parameter cache without `ROTATE_PC_PTR` (a GFX10.3 field). That is the order
  larp's translator assumes (it lowers the console's `v_interp_*` with P0 as vertex 0).
- Effect (runs 4 vs 5): 1,252 refused graphics pipelines -> 0; draws per frame ~450 -> ~810.

Build (tools-src/mesa-26.3.1, RADV only, Haswell-tuned):
    meson setup build-larp --prefix=$PWD/../mesa-larp --buildtype=release -Db_ndebug=true \
      -Dc_args='-march=haswell -mtune=haswell' -Dcpp_args='-march=haswell -mtune=haswell' \
      -Dvulkan-drivers=amd -Dgallium-drivers= -Dplatforms=x11,wayland -Dllvm=disabled -Dvideo-codecs= \
      -Dglx=disabled -Degl=disabled -Dgbm=disabled -Dopengl=false -Dgles1=disabled -Dgles2=disabled \
      -Dvulkan-layers= -Dtools= -Dbuild-tests=false
    ninja -C build-larp install
run.sh uses it for --gpu amd (VK_DRIVER_FILES); LARP_SYSTEM_MESA=1 for the system's.
