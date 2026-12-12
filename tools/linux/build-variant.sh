#!/usr/bin/env bash
# Build larp from any branch or commit into its own named folder, work/bin-<kind>.<name>, without touching the
# src checkout or the other builds. This is how the bench's and play.sh's named builds are made
# (release.vodkab, play.vodkab, diag.copybatches, tracy.hoist, ...).
#
#   tools/linux/build-variant.sh KIND NAME [REF]
#     KIND  release  plain release with logging (what the bench measures; what a GitHub release ships)
#           diag     release + `diagnostics` (trace logging, capture switches, copy stamps; never for fps)
#           tracy    release + the Tracy client (bench --tracy; never for fps)
#           play     to play: fat LTO, haswell, no debug info, logging compiled out (what play.sh is for)
#     NAME  the folder suffix: work/bin-KIND.NAME. Say what it is: vodkab, hoist2, at3a274a5a
#     REF   a branch, tag or commit. Left out: the src checkout as it is (uncommitted changes included).
#           Given: built in a detached worktree on the Kingston drive (larp-build/wt-<NAME>), checked out at REF.
#
#   Then: ./play.sh --build KIND.NAME        or   bench.py enqueue route --profile KIND.NAME ...
#
# The cargo target folder goes on the Kingston drive when it is mounted (build output only: never read by runs).
# Everything a run reads (larp.exe, shader-replace) is copied to work/ on the root disk.
# Waits while a game or a bench job runs: a build takes every core (the user playing stutters; a measured run is spoiled).
set -euo pipefail
kind=${1:?KIND: release, diag, tracy or play}; name=${2:?NAME}; ref=${3:-}
. "$(dirname "$0")/env.sh"
K=/run/media/carl/Kingston/larp-build
case "$kind" in release|diag|tracy|play) ;; *) echo "unknown KIND $kind" >&2; exit 1 ;; esac
[[ "$name" =~ ^[A-Za-z0-9_-]+$ ]] || { echo "NAME: letters, digits, - and _ only" >&2; exit 1; }

if [ -n "$ref" ]; then
    [ -d "$K" ] || { echo "Kingston drive not mounted: worktrees for REF builds live there" >&2; exit 1; }
    tree="$K/wt-$name"
    [ -d "$tree" ] || git -C "$LARP_SRC" worktree add --detach "$tree" "$ref"
    git -C "$tree" checkout -q --detach "$ref"
else
    tree="$LARP_SRC"
fi
desc="$(git -C "$tree" describe --tags --always --dirty) ($(git -C "$tree" rev-parse --abbrev-ref HEAD | sed 's/^HEAD$/detached/'), $(git -C "$tree" rev-parse --short=8 HEAD))"
[ -d "$K" ] && export CARGO_TARGET_DIR="$K/target-variant-$name-$kind" || export CARGO_TARGET_DIR="$tree/target-variant-$kind"
export XWIN_CACHE_DIR="${XWIN_CACHE_DIR:-$HOME/.cache/cargo-xwin}"
[ -x "$DXC" ] || { echo "no dxc at $DXC" >&2; exit 1; }

# Never beside a game (the user playing, or a bench job): a build takes every core.
while python3 "$LARP_SRC/tools/bench/bench.py" status 2>/dev/null | grep -q "^run " || pgrep -f "[l]arp\.exe run|[v]esper\.exe" >/dev/null; do
    echo "a game or bench job is running: waiting ($(date +%T))"; sleep 60
done

case "$kind" in
    release) args=(--release); dir=release ;;
    diag)    args=(--profile diag --features diagnostics); dir=diag ;;
    tracy)   args=(--profile tracy --features tracy); dir=tracy ;;
    play)    args=(--release --features tracing/release_max_level_off); dir=release
             export CARGO_PROFILE_RELEASE_DEBUG=false CARGO_PROFILE_RELEASE_STRIP=symbols
             export CARGO_PROFILE_RELEASE_LTO=fat CARGO_PROFILE_RELEASE_CODEGEN_UNITS=1
             export RUSTFLAGS="-C target-cpu=haswell" CFLAGS="-march=haswell" CXXFLAGS="-march=haswell" ;;
esac
echo "== building $kind.$name from $desc"
( cd "$tree" && cargo xwin build --target x86_64-pc-windows-msvc -p larp "${args[@]}" )

bin="$LARP_WORK/bin-$kind.$name"
mkdir -p "$bin"
out="$CARGO_TARGET_DIR/x86_64-pc-windows-msvc/$dir"
cp -f "$out/larp.exe" "$bin/"
if [ "$kind" != play ] && [ -f "$out/larp.pdb" ]; then cp -f "$out/larp.pdb" "$bin/"; else rm -f "$bin/larp.pdb"; fi
for f in msvcp140.dll vcruntime140.dll vcruntime140_1.dll SDL3.dll D3D12 dlss fsr; do
    [ -e "$bin/$f" ] || ln -s "$LARP_RELEASE/bin/$f" "$bin/$f"
done
# The replacement shaders this tree's build.rs compiled (always under <tree>/target): a copy on the root disk.
rm -rf "$bin/shader-replace"; cp -a "$tree/target/shader-replace" "$bin/shader-replace"
echo "$kind.$name: $desc; built $(date +%F\ %T) by build-variant.sh" > "$bin/BUILD.txt"
echo "staged $bin: $(sha256sum "$bin/larp.exe" | cut -c1-16)"
echo "add it to docs/fork/branches.md (Builds) if it is kept"
