#!/bin/bash
# Build, test and package a fork test release (Windows + Linux, FULL and UPDATE zips). Does not publish: publish.sh.
#
#   tools/fork-release/release.sh TAG TREE BASE OVERLAY [SWITCH...]
#     TAG      the release tag, e.g. vodka-1211-test1 (shown in the game's window title)
#     TREE     the worktree to build, clean, on the branch to release (e.g. ~/git/larp/wt-vodka-b on release/vodka-1211)
#     BASE     the last release's commit: its tests run the same way, and only failures new at TREE stop publish.sh
#     OVERLAY  the release's files beside the zips: tools/fork-release/overlays/<name> (FORK-README.txt, INSTALL-UPDATE.txt,
#              notes-head.md, windows/launch.ps1 + options.ini with the release's defaults)
#     SWITCH   LARP_* switches the exe must contain (a check that the right branch was built)
#   SKIP_TESTS=1: reuse the last test results.
#
# Logging stays on in release builds (users attach logs to bug reports); only play builds compile it out.
# Writes to the Kingston drive: larp-pkg/{stage,out}-TAG, test logs, the cargo target folders. Pauses the bench while
# it builds and lets it go after, unless it was paused already (by play.sh: then it stays paused).
set -uo pipefail
TAG=${1:?TAG}; S=$(cd "${2:?TREE}" && pwd); BASE_C=${3:?BASE commit}; O=$(cd "${4:?OVERLAY}" && pwd); shift 4
SWITCHES=("$@")
L=/home/carl/git/larp; K=/run/media/carl/Kingston; P=$K/larp-pkg; T=x86_64-pc-windows-msvc
log() { echo "== $* $(date +%T)"; }
cd "$S"
BR=$(git branch --show-current); [ -n "$BR" ] || { echo "$S is not on a branch"; exit 1; }
[ -z "$(git status --porcelain --untracked-files=no)" ] || { echo "$S has changes"; exit 1; }
HEAD_C=$(git rev-parse --short=8 HEAD)
echo "$TAG: $BR $HEAD_C, base $BASE_C, overlay $O" > $P/release-$TAG.info
if [ -e $L/work/bench/pause ]; then log "bench already paused: left so"; else
  until ! python3 $L/src/tools/bench/bench.py status | grep -q "^run "; do sleep 30; done
  touch $L/work/bench/pause; trap 'rm -f $L/work/bench/pause; echo "bench unpaused"' EXIT; log "bench paused"; fi
while pgrep -f "[l]arp\.exe run" >/dev/null; do log "a game is running: waiting"; sleep 60; done
. tools/linux/env.sh
export WINEPREFIX=$K/larp-build/wine-tests  # tests never share the game prefix
export XWIN_CACHE_DIR="${XWIN_CACHE_DIR:-$HOME/.cache/cargo-xwin}"
pkgs=$(cargo metadata --no-deps --format-version 1 | python3 -c 'import json,sys; print(" ".join(p["name"] for p in json.load(sys.stdin)["packages"]))')
runtests() { # dir target-dir out
  ( cd "$1"; export CARGO_TARGET_DIR=$2
    for p in $pkgs; do echo "### $p"; cargo xwin test --target $T -p $p --no-fail-fast -- --skip ::gpu:: 2>&1; echo "### $p rc=$?"; done ) > "$3" 2>&1
  grep -E "^### .* rc=|^test result:" "$3" | sed 's/finished in.*//'
}
if [ "${SKIP_TESTS:-}" != 1 ]; then
  [ -d $K/larp-build/wt-base ] || git -C $L/src worktree add --detach $K/larp-build/wt-base $BASE_C
  git -C $K/larp-build/wt-base checkout -q --detach $BASE_C || { echo "wt-base checkout failed"; exit 1; }
  log "tests HEAD $HEAD_C"; runtests "$S" $K/larp-build/target-test-head $P/$TAG-test-head.log
  log "tests base $BASE_C"; runtests $K/larp-build/wt-base $K/larp-build/target-test-base $P/$TAG-test-base.log
  grep -E "^test .* \.\.\. FAILED$" $P/$TAG-test-head.log | sort -u > $P/$TAG-fail-head.txt
  grep -E "^test .* \.\.\. FAILED$" $P/$TAG-test-base.log | sort -u > $P/$TAG-fail-base.txt
  log "failures: head $(wc -l < $P/$TAG-fail-head.txt), base $(wc -l < $P/$TAG-fail-base.txt)"
  echo "NEW at head (not failing at base):"; comm -23 $P/$TAG-fail-head.txt $P/$TAG-fail-base.txt
  echo "fixed at head:"; comm -13 $P/$TAG-fail-head.txt $P/$TAG-fail-base.txt
else log "tests skipped (SKIP_TESTS=1; results of the last run kept)"; fi
log "release build"
export CARGO_TARGET_DIR=$K/larp-build/target-release-$TAG
LARP_BUILD="fork $TAG" cargo xwin build --target $T -p larp --release > $P/$TAG-build.log 2>&1 || { tail -30 $P/$TAG-build.log; exit 1; }
EXE=$CARGO_TARGET_DIR/$T/release/larp.exe; ls -la $EXE
grep -aq "fork $TAG" $EXE || { echo "LARP_BUILD not in exe"; exit 1; }
for v in "${SWITCHES[@]}"; do grep -aq "$v" $EXE || { echo "exe lacks $v"; exit 1; }; done
SR=$S/target/shader-replace; echo "shader-replace files: $(find -L $SR -type f | wc -l)"
log "package"
rm -rf $P/stage-$TAG; mkdir -p $P/stage-$TAG $P/out-$TAG
for flavor in amd linux; do
  case $flavor in amd) name=windows; up=$P/upstream/v1.3.1-amd-rc.3-larp-v1.3.1-amd-rc.3-windows-amd-FULL.zip;;
                  linux) name=linux; up=$P/upstream/v1.3.1-linux-rc.3-larp-v1.3.1-linux-rc.3-linux-FULL.zip;; esac
  st=$P/stage-$TAG/$name; mkdir -p $st; (cd $st; unzip -q $up)
  cp -f $EXE $st/Larp/bin/larp.exe
  rm -rf $st/Larp/bin/shader-replace; cp -rL $SR $st/Larp/bin/shader-replace
  [ $flavor = amd ] && [ -d $O/windows ] && { cp -f $O/windows/launch.ps1 $st/Larp/bin/launch.ps1; cp -f $O/windows/options.ini $st/Larp/options.ini; }
  [ $flavor = linux ] && { rm -rf $st/Larp/linux; cp -r $S/linux $st/Larp/linux; cp -f $S/docs/linux.md $st/Larp/docs/linux.md; }
  mkdir -p $st/Larp/profiling
  cp $S/docs/profiling.md $S/tools/bench/analysis/spotlog.py $L/work/bench/spots-busy30.txt $st/Larp/profiling/
  sed -e "s/@TAG@/$TAG/" -e "s/@COMMIT@/$HEAD_C/" -e "s/@FLAVOR@/$flavor/" -e "s#@BRANCH@#$BR#" $O/FORK-README.txt > $st/Larp/FORK-README.txt
  [ $flavor = amd ] && sed -i 's/$/\r/' $st/Larp/FORK-README.txt
  echo "larp.exe built $(date -r $EXE '+%F %T'); $TAG, commit $HEAD_C ($BR, Carl-Llewellyn/larp fork; cross-built on Linux); package files from LarpCity v1.3.1-$flavor-rc.3" > $st/Larp/BUILD.txt
  (cd $st; rm -f $P/out-$TAG/larp-$TAG-$name-FULL.zip; zip -qr -X $P/out-$TAG/larp-$TAG-$name-FULL.zip Larp)
  cp $O/INSTALL-UPDATE.txt $st/INSTALL-UPDATE.txt
  upd=(Larp/bin/larp.exe Larp/bin/shader-replace Larp/FORK-README.txt Larp/BUILD.txt Larp/profiling INSTALL-UPDATE.txt)
  [ $flavor = amd ] && [ -d $O/windows ] && upd+=(Larp/bin/launch.ps1)
  [ $flavor = linux ] && upd+=(Larp/linux Larp/docs/linux.md)
  (cd $st; rm -f $P/out-$TAG/larp-$TAG-$name-UPDATE.zip; zip -qr -X $P/out-$TAG/larp-$TAG-$name-UPDATE.zip "${upd[@]}")
done
(cd $P/out-$TAG; sha256sum larp-$TAG-*.zip > SHA256SUMS.txt; echo "$(sha256sum $EXE | cut -d' ' -f1)  larp.exe (inside all zips)" >> SHA256SUMS.txt; cat SHA256SUMS.txt; ls -la)
log "done"
