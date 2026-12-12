#!/bin/bash
# Publish a release that release.sh built: push the branch and an annotated tag, then a GitHub pre-release with the
# zips. Public and permanent: only when the user has said to publish this one.
#
#   tools/fork-release/publish.sh TAG "TITLE"
#     TITLE  the release title, e.g. "Fork test build vodka-1211-test1: perf-1210-test1 + vodka optimisations"
#   Reads TREE, branch, BASE and OVERLAY from release.sh's record (larp-pkg/release-TAG.info).
# Stops if release.sh did not finish, a test fails at the head but not at the base, the package came from another
# commit, or a commit since BASE carries an AI attribution line.
set -euo pipefail
TAG=${1:?TAG}; TITLE=${2:?TITLE}
P=/run/media/carl/Kingston/larp-pkg; OUT=$P/out-$TAG; INFO=$P/release-$TAG.info
[ -f $INFO ] || { echo "no $INFO: run release.sh first"; exit 1; }
read -r _ BR HEAD_C _ BASE_C _ O < <(sed 's/,//g' $INFO)
[ -f $OUT/SHA256SUMS.txt ] || { echo "release.sh has not finished (no $OUT/SHA256SUMS.txt)"; exit 1; }
if [ -f $P/$TAG-fail-head.txt ]; then
  new=$(comm -23 $P/$TAG-fail-head.txt $P/$TAG-fail-base.txt)
  [ -z "$new" ] || { echo "tests failing at head but not at base:"; echo "$new"; echo "not publishing"; exit 1; }
fi
S=$(git -C /home/carl/git/larp/src worktree list --porcelain | awk -v b="refs/heads/$BR" '/^worktree /{w=$2} $0=="branch "b{print w}')
[ -n "$S" ] || { echo "no worktree on $BR"; exit 1; }
cd "$S"
[ "$(git rev-parse --short=8 HEAD)" = "$HEAD_C" ] || { echo "$BR moved since release.sh ($HEAD_C)"; exit 1; }
grep -q "commit $HEAD_C" $P/stage-$TAG/windows/Larp/BUILD.txt || { echo "package was built from another commit"; exit 1; }
git log --format=%B $BASE_C..HEAD | grep -qiE "co-authored-by: claude|generated with \[?claude" && { echo "attribution lines left: strip them first"; exit 1; }
git push git@github.com:Carl-Llewellyn/larp.git $BR
git tag -a $TAG -m "fork test build $TAG" HEAD
git push git@github.com:Carl-Llewellyn/larp.git $TAG
{ cat $O/notes-head.md; echo '```'; cat $OUT/SHA256SUMS.txt; echo '```'; } > $P/notes-$TAG.md
gh release create $TAG -R Carl-Llewellyn/larp --prerelease --verify-tag --title "$TITLE" \
  --notes-file $P/notes-$TAG.md $OUT/larp-$TAG-*.zip $OUT/SHA256SUMS.txt
gh release view $TAG -R Carl-Llewellyn/larp --json url,assets --jq '.url, (.assets[] | "  \(.name) \(.size)")'
