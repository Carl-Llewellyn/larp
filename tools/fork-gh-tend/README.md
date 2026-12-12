# larp-gh-tend: the fork's GitHub chores, hourly

Upstream larpcity/larp runs GitHub Actions for its chores. The fork does the same work from a small static Go
program on the user's web server (no Actions minutes, no Python there), as the Carl-Llewellyn account.

| Job | What |
|---|---|
| stale | upstream's `actions/stale` settings: issues labelled `needs-logs` get a reminder, then close |
| malware | upstream's anti-malware guard: comments with download links to executables or archives are hidden and reported |
| prgroups | a Go port of upstream's `tools/pr-groups/pr_groups.py`: each open PR gets one "related PRs" comment, kept current (checked against the Python on 680 upstream PRs: same groups) |

On the server: binary `/opt/larp-gh-tend/larp-gh-tend`, source `/opt/larp-gh-tend/src/`, units
`larp-gh-tend.service` (oneshot, DynamicUser, the token handed over with `LoadCredential`) and
`larp-gh-tend.timer` (hourly). Token: a fine-grained PAT for the fork only (issues and PRs read/write) in
`/etc/larp-gh-tend/token` (root, 600). Logs: `journalctl -u larp-gh-tend`.

Change it here, then on the server:

    scp main.go go.mod root@<server>:/opt/larp-gh-tend/src/
    ssh root@<server> 'cd /opt/larp-gh-tend/src && CGO_ENABLED=0 go build -o ../larp-gh-tend . && ../larp-gh-tend -repo Carl-Llewellyn/larp -dry-run'

`-dry-run` prints what it would do and changes nothing.
