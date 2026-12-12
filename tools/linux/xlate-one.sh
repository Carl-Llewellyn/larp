#!/usr/bin/env bash
# Translate single game shaders offline with one larp.exe and make their pipelines on the GTX 1080 Ti (vkd3d-proton,
# own prefix): larp.exe translate --pipelines --list. Prints each SPIR-V vkd3d-proton dumped and whether Wine logged an
# exception in a Unix call. Usage: xlate-one.sh <larp.exe> <container.cdxil>...
EXE=${1:?larp.exe}; shift
STAMP=$(date +%Y%m%d-%H%M%S); O=/run/media/carl/Kingston/larp-build/xlate/$STAMP-$(basename $(dirname $EXE)); mkdir -p $O/shaders; chmod 777 $O/shaders
winp() { echo "Z:${1//\//\\}"; }
args=(); for c in "$@"; do cp "$c" $O/; args+=("$(winp $O/$(basename $c))"); done
export WINEPREFIX=/run/media/carl/Kingston/larp-build/probe-prefix WINEDLLOVERRIDES="d3d12,d3d12core,dxgi=n,b"
export VKD3D_FILTER_DEVICE_NAME="GTX 1080" __NV_PRIME_RENDER_OFFLOAD=1 __VK_LAYER_NV_optimus=NVIDIA_only
export __GL_SHADER_DISK_CACHE=0 VKD3D_SHADER_DUMP_PATH=$O/shaders VKD3D_SHADER_CACHE_PATH=0 WINEDEBUG="+timestamp,err+all"
export LARP_SHADER_REPLACE=0 LARP_EMIT_DUMP="$(winp $O)" LARP_CACHE_DIR="$(winp $O/cache)"
cd $O
sudo -n -E -u "$USER" -g nvgpu -- env PATH="$PATH" wine "$EXE" translate --pipelines --list --jobs 1 "${args[@]}" > out.txt 2> wine.txt
echo "exit $?" >> out.txt
WINEPREFIX=$WINEPREFIX wineserver -w
echo "== $EXE ($O)"
grep -E "pipeline created|fail|error|unsupported" out.txt | head -5 | cut -c1-160
for s in $O/shaders/*.spv; do [ -f "$s" ] && echo "spv $(basename $s .spv) $(stat -c %s $s) bytes"; done
echo "exceptions in Unix calls: $(grep -c 'in Unix call' wine.txt)"; tail -1 out.txt
