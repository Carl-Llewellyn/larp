# Fork releases (GitHub pre-releases on Carl-Llewellyn/larp)

A fork release is upstream's v1.3.1 rc.3 package (Windows and Linux FULL zips, kept on the Kingston drive in
`larp-pkg/upstream/`) with our `larp.exe`, our `shader-replace/`, the Linux launcher from the branch, and the
release's own files (`overlays/<name>/`), as FULL and UPDATE zips. Release builds keep logging (users attach logs to
bug reports); only play builds compile it out.

1. **A branch to release.** Usually a `release/<name>` branch cut from the branch to ship, in its own worktree,
   with the launcher defaults the release should have (`linux/run.sh`, `linux/config.example.env`) and no AI
   attribution lines (`git log --format=%B <base>..HEAD | grep -i co-authored`).
2. **An overlay**: copy `overlays/vodka/` to `overlays/<name>/` and edit it: `FORK-README.txt` (`@TAG@`,
   `@COMMIT@`, `@FLAVOR@`, `@BRANCH@` are filled in), `INSTALL-UPDATE.txt`, `notes-head.md` (the release notes:
   what it adds, measured numbers with their runs, known issues), `windows/launch.ps1` + `windows/options.ini` (the
   Windows launcher with the release's defaults as `options.ini` keys).
3. **Build, test, package** (pauses the bench; tests run in their own prefix; about an hour with tests):

       tools/fork-release/release.sh vodka-1211-test1 ~/git/larp/wt-vodka-b 4a21a6c3 tools/fork-release/overlays/vodka \
           LARP_RT_FALLBACK LARP_MESH_HOIST LARP_DEFER_LISTS LARP_HEAP_GAP

   The third argument is the last release's commit: its tests run too, and only failures new at the head count.
   Output: Kingston `larp-pkg/out-<tag>/` (zips, `SHA256SUMS.txt`).
4. **Show the user** the notes and the test diff. **Publish only on their yes** (public, permanent):

       tools/fork-release/publish.sh vodka-1211-test1 "Fork test build vodka-1211-test1: perf-1210-test1 + vodka optimisations"

   It pushes the branch and an annotated tag over SSH and creates the pre-release with the zips.

Releases so far: `417-test-2` (Pascal stack test build), `perf-1210-test1` (v131-merge 4a21a6c3),
`vodka-1211-test1` (release/vodka-1211 6de1bacc). User-facing guide to the channels: `docs/releases.md`.
