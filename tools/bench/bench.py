#!/usr/bin/env python3
"""larp bench: a queue of runs, a watcher for each, and a database of everything that happened.

    bench.py enqueue warm   [--gpu amd] [--profile release] [--timeout S]   run until pipelines are all made (front end)
    bench.py enqueue smoke  [...]                                           start, reach the menu, stop
    bench.py daemon                                                         run queued jobs (systemd --user: larp-bench)
    bench.py status                                                         daemon, current run (live state), queue
    bench.py runs [-n N]                                                    recent runs with the phases each reached
    bench.py show RUN                                                       one run: setup, phases, samples, errors, artifacts
    bench.py setups                                                         every setup and how often it ran, by outcome

Everything lives in work/bench/: bench.db (SQLite), status.json (the live state, rewritten each second),
beacon-<run>.json (larp's own state file, LARP_BEACON), daemon.log.

A setup is what makes runs comparable: runner, its build (BUILD.txt + sha256 of the exe), GPU, profile and the
switches. A run's state comes from larp's beacon (the title's own functions: in-game tick, render-phase
creation, frame posts; apps/larp/src/beacon.rs), never from frame rates. Numbers are only ever recorded with
the phase they were taken in.
"""
import argparse, hashlib, json, os, re, signal, sqlite3, subprocess, sys, time
from pathlib import Path

SRC = Path(__file__).resolve().parents[2]
ROOT = SRC.parent
WORK = Path(os.environ.get("LARP_WORK", ROOT / "work"))
BENCH = WORK / "bench"
DB = BENCH / "bench.db"
STATUS = BENCH / "status.json"
RUN_SH = SRC / "tools/linux/run.sh"

SCHEMA = """
CREATE TABLE IF NOT EXISTS setups(id INTEGER PRIMARY KEY, key TEXT UNIQUE, runner TEXT, build TEXT, exe_sha256 TEXT,
  profile TEXT, gpu TEXT, switches TEXT, created REAL);
CREATE TABLE IF NOT EXISTS jobs(id INTEGER PRIMARY KEY, kind TEXT, params TEXT, status TEXT, created REAL,
  started REAL, ended REAL, run_id INTEGER, note TEXT);
CREATE TABLE IF NOT EXISTS runs(id INTEGER PRIMARY KEY, job_id INTEGER, setup_id INTEGER, kind TEXT, started REAL,
  ended REAL, status TEXT, end_reason TEXT, exit_code INTEGER, log TEXT, max_phase TEXT, seq INTEGER);
CREATE TABLE IF NOT EXISTS phases(run_id INTEGER, t REAL, phase TEXT, detail TEXT);
CREATE TABLE IF NOT EXISTS samples(run_id INTEGER, t REAL, phase TEXT, data TEXT);
CREATE TABLE IF NOT EXISTS errors(run_id INTEGER, key TEXT, level TEXT, first_t REAL, last_t REAL, count INTEGER,
  text TEXT, PRIMARY KEY(run_id, key));
CREATE TABLE IF NOT EXISTS artifacts(run_id INTEGER, kind TEXT, path TEXT, t REAL);
"""
PHASE_ORDER = ["launched", "mapped", "starting", "front", "pipelines_done", "building", "in_game", "in_area"]
ANSI = re.compile(r"\x1b\[[0-9;]*m")


def db():
    BENCH.mkdir(parents=True, exist_ok=True)
    c = sqlite3.connect(DB, timeout=30, isolation_level=None)
    c.row_factory = sqlite3.Row
    c.execute("PRAGMA journal_mode=WAL")
    c.executescript(SCHEMA)
    return c


def winpath(p):
    return "Z:" + str(p).replace("/", "\\")


def bin_dir(profile):
    return WORK / f"bin-{profile}"


def setup_for(c, p):
    exe = bin_dir(p["profile"]) / "larp.exe"
    build = (bin_dir(p["profile"]) / "BUILD.txt").read_text().strip() if (bin_dir(p["profile"]) / "BUILD.txt").exists() else "?"
    sha = hashlib.sha256(exe.read_bytes()).hexdigest()
    switches = json.dumps(p.get("env", {}), sort_keys=True)
    key = hashlib.sha256(json.dumps(["larp", sha, p["profile"], p["gpu"], switches]).encode()).hexdigest()[:16]
    c.execute("INSERT OR IGNORE INTO setups(key,runner,build,exe_sha256,profile,gpu,switches,created) VALUES(?,?,?,?,?,?,?,?)",
              (key, "larp", build, sha, p["profile"], p["gpu"], switches, time.time()))
    return c.execute("SELECT id FROM setups WHERE key=?", (key,)).fetchone()[0]


class Watch:
    """One run: launches it, follows its log and beacon, records phases/samples/errors, decides when it ends."""

    def __init__(self, c, job):
        self.c, self.job = c, job
        self.p = json.loads(job["params"])
        self.kind = job["kind"]
        setup = setup_for(c, self.p)
        seq = c.execute("SELECT COUNT(*) FROM runs WHERE setup_id=?", (setup,)).fetchone()[0] + 1
        cur = c.execute("INSERT INTO runs(job_id,setup_id,kind,started,status,seq,max_phase) VALUES(?,?,?,?,?,?,?)",
                        (job["id"], setup, self.kind, time.time(), "running", seq, "launched"))
        self.run = cur.lastrowid
        self.setup, self.seq = setup, seq
        c.execute("UPDATE jobs SET run_id=? WHERE id=?", (self.run, job["id"]))
        self.beacon = BENCH / f"beacon-{self.run}.json"
        self.t0 = time.time()
        self.phase = None
        self.max_phase = "launched"
        self.log = None
        self.log_pos = 0
        self.last_beacon_t = None
        self.last_beacon_change = time.time()
        self.pipelines_zero_since = None
        self.state = {}

    def mark(self, phase, detail=""):
        t = time.time() - self.t0
        self.c.execute("INSERT INTO phases VALUES(?,?,?,?)", (self.run, t, phase, detail))
        if phase in PHASE_ORDER and PHASE_ORDER.index(phase) > PHASE_ORDER.index(self.max_phase):
            self.max_phase = phase
            self.c.execute("UPDATE runs SET max_phase=? WHERE id=?", (phase, self.run))
        log(f"run {self.run}: {phase} {detail}")

    def error(self, level, text):
        key = re.sub(r"0x[0-9a-f]+|[0-9a-f]{16,}|\d+(\.\d+)?", "#", text)[:300]
        t = time.time() - self.t0
        self.c.execute("""INSERT INTO errors VALUES(?,?,?,?,?,1,?) ON CONFLICT(run_id,key)
                          DO UPDATE SET count=count+1,last_t=excluded.last_t""", (self.run, key, level, t, t, text[:2000]))

    def start(self):
        env = dict(os.environ)
        env.update(self.p.get("env", {}))
        env["LARP_BEACON"] = winpath(self.beacon)
        args = [str(RUN_SH), "--profile", self.p["profile"], "--gpu", self.p["gpu"]] + self.p.get("args", [])
        self.proc = subprocess.Popen(args, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
                                     start_new_session=True)
        # run.sh prints "log: <path>" first.
        for _ in range(50):
            line = self.proc.stdout.readline()
            m = re.match(r"log: (\S+)", line or "")
            if m:
                self.log = Path(m.group(1))
                self.c.execute("UPDATE runs SET log=? WHERE id=?", (str(self.log), self.run))
                self.c.execute("INSERT INTO artifacts VALUES(?,?,?,?)", (self.run, "log", str(self.log), time.time()))
                break
        self.mark("launched", " ".join(args))

    def read_log(self):
        if not self.log or not self.log.exists():
            return
        with open(self.log, errors="replace") as f:
            f.seek(self.log_pos)
            data = f.read()
            self.log_pos = f.tell()
        for line in data.splitlines():
            line = ANSI.sub("", line)
            if line.startswith("mapped at"):
                self.mark("mapped", line.split(None, 2)[2])
            elif " WARN " in line or ":warn:" in line or line.startswith("warn:"):
                self.error("warn", line)
            elif " ERROR " in line or ":err:" in line or "panic" in line or line.startswith("err:"):
                self.error("error", line)
            elif m := re.search(r"([\d.]+) fps, ([\d.]+) ms/frame", line):
                # larp's 5-second host report: kept with the phase it was taken in, never as a result by itself.
                self.c.execute("INSERT INTO samples VALUES(?,?,?,?)", (self.run, time.time() - self.t0, self.phase or "?",
                               json.dumps({"host_report": line[line.find(m.group(0)):][:400]})))

    def read_beacon(self):
        try:
            b = json.loads(self.beacon.read_text())
        except (OSError, ValueError):
            return
        if b.get("t") != self.last_beacon_t:
            self.last_beacon_t = b.get("t")
            self.last_beacon_change = time.time()
        self.state = b
        ph = b["phase"]
        pl = b["pipelines"]
        busy = pl["making"] + pl["queued"]
        if ph != self.phase:
            self.mark(ph, f"ticks {b['ticks']} frames {b['frames']} pipelines making {pl['making']} queued {pl['queued']}")
            self.phase = ph
        if busy == 0 and ph in ("front", "in_game"):
            if self.pipelines_zero_since is None:
                self.pipelines_zero_since = time.time()
            elif time.time() - self.pipelines_zero_since > 30 and self.max_phase in ("front",):
                self.mark("pipelines_done", f"made {pl['made']} loaded {pl['loaded']}, nothing queued for 30 s")
        else:
            self.pipelines_zero_since = None
        self.c.execute("INSERT INTO samples VALUES(?,?,?,?)", (self.run, time.time() - self.t0, ph, json.dumps(b)))

    def done_reason(self):
        """Why the run should end now, or None."""
        elapsed = time.time() - self.t0
        if self.proc.poll() is not None:
            return "exited"
        if elapsed > self.p.get("timeout", 1800):
            return "timeout"
        if self.last_beacon_t is not None and time.time() - self.last_beacon_change > 120:
            return "hung (beacon not updated for 120 s)"
        if self.last_beacon_t is None and elapsed > 300:
            return "no beacon after 300 s"
        goal = self.p.get("until")
        if goal and goal in PHASE_ORDER and PHASE_ORDER.index(self.max_phase) >= PHASE_ORDER.index(goal):
            return f"reached {goal}"
        return None

    def write_status(self):
        st = {"t": time.time(), "daemon_pid": os.getpid(), "job": self.job["id"], "run": self.run, "setup": self.setup,
              "seq_in_setup": self.seq, "kind": self.kind, "elapsed_s": round(time.time() - self.t0, 1),
              "phase": self.phase, "max_phase": self.max_phase, "beacon": self.state, "log": str(self.log)}
        tmp = STATUS.with_suffix(".tmp")
        tmp.write_text(json.dumps(st, indent=1))
        tmp.replace(STATUS)

    def stop(self):
        if self.proc.poll() is None:
            for sig, wait in ((signal.SIGINT, 20), (signal.SIGTERM, 10), (signal.SIGKILL, 5)):
                try:
                    os.killpg(self.proc.pid, sig)
                except ProcessLookupError:
                    break
                try:
                    self.proc.wait(wait)
                    break
                except subprocess.TimeoutExpired:
                    pass
        # Wine leaves its server; the title's process is ours to end if it outlived run.sh.
        subprocess.run(["pkill", "-f", r"bin-[a-z]+/larp\.exe"], check=False)

    def go(self):
        self.start()
        reason = None
        while reason is None:
            time.sleep(1)
            self.read_log()
            self.read_beacon()
            self.write_status()
            reason = self.done_reason()
        stopped_by_us = reason != "exited"
        self.mark("stopping", reason)
        self.stop()
        self.read_log()
        code = self.proc.returncode
        status = "ok" if (reason.startswith("reached")) else ("crashed" if not stopped_by_us else "failed")
        self.c.execute("UPDATE runs SET ended=?,status=?,end_reason=?,exit_code=? WHERE id=?",
                       (time.time(), status, reason, code, self.run))
        self.mark("ended", f"{status}: {reason}, exit {code}")
        return status, reason


def log(msg):
    line = f"{time.strftime('%F %T')} {msg}"
    print(line, flush=True)
    with open(BENCH / "daemon.log", "a") as f:
        f.write(line + "\n")


KINDS = {
    "warm": {"until": "pipelines_done", "timeout": 2400},
    "smoke": {"until": "front", "timeout": 600},
    "explore": {"until": "in_area", "timeout": 3600},  # stays up for driving it by hand/keys; ends at timeout
}


def cmd_enqueue(a):
    c = db()
    p = dict(KINDS[a.kind])
    p.update({"gpu": a.gpu, "profile": a.profile, "env": dict(e.split("=", 1) for e in a.env), "args": a.args})
    if a.timeout:
        p["timeout"] = a.timeout
    for _ in range(a.count):
        jid = c.execute("INSERT INTO jobs(kind,params,status,created) VALUES(?,?,?,?)",
                        (a.kind, json.dumps(p), "queued", time.time())).lastrowid
        print(f"job {jid}: {a.kind} {p}")


def cmd_daemon(a):
    c = db()
    # A job left running by a daemon that died: mark it, never pretend it finished.
    for j in c.execute("SELECT id, run_id FROM jobs WHERE status='running'").fetchall():
        c.execute("UPDATE jobs SET status='interrupted', ended=? WHERE id=?", (time.time(), j["id"]))
        c.execute("UPDATE runs SET status='interrupted', ended=?, end_reason='daemon restarted' WHERE id=? AND ended IS NULL",
                  (time.time(), j["run_id"]))
    log(f"daemon {os.getpid()} up")
    while True:
        j = c.execute("SELECT * FROM jobs WHERE status='queued' ORDER BY id LIMIT 1").fetchone()
        if not j:
            STATUS.write_text(json.dumps({"t": time.time(), "daemon_pid": os.getpid(), "idle": True}))
            time.sleep(3)
            continue
        c.execute("UPDATE jobs SET status='running', started=? WHERE id=?", (time.time(), j["id"]))
        try:
            status, reason = Watch(c, j).go()
            c.execute("UPDATE jobs SET status=?, ended=?, note=? WHERE id=?", ("done" if status == "ok" else status, time.time(), reason, j["id"]))
        except Exception as e:  # recorded, the daemon goes on
            log(f"job {j['id']}: {e!r}")
            c.execute("UPDATE jobs SET status='error', ended=?, note=? WHERE id=?", (time.time(), repr(e), j["id"]))


def fmt_t(t):
    return time.strftime("%m-%d %H:%M:%S", time.localtime(t)) if t else "-"


def cmd_status(a):
    c = db()
    st = json.loads(STATUS.read_text()) if STATUS.exists() else {}
    alive = st.get("daemon_pid") and Path(f"/proc/{st['daemon_pid']}").exists() and time.time() - st.get("t", 0) < 30
    print(f"daemon: {'up pid ' + str(st['daemon_pid']) if alive else 'DOWN'}")
    if st.get("run"):
        b = st.get("beacon") or {}
        pl = b.get("pipelines", {})
        print(f"run {st['run']} ({st['kind']}, setup {st['setup']} run #{st['seq_in_setup']}): {st['elapsed_s']} s, "
              f"phase {st['phase']} (furthest {st['max_phase']})")
        if b:
            print(f"  ticks {b['ticks']} ({b['tick_hz']}/s)  frames {b['frames']} ({b['frame_hz']}/s)  sessions {b['sessions']}  "
                  f"pipelines made {pl.get('made')} loaded {pl.get('loaded')} making {pl.get('making')} queued {pl.get('queued')}")
        print(f"  log {st['log']}")
    q = c.execute("SELECT id,kind,created FROM jobs WHERE status='queued' ORDER BY id").fetchall()
    print(f"queue: {len(q)}" + "".join(f"\n  job {r['id']} {r['kind']} since {fmt_t(r['created'])}" for r in q))


def cmd_runs(a):
    c = db()
    for r in c.execute("""SELECT r.*, s.profile, s.gpu, s.build FROM runs r JOIN setups s ON s.id=r.setup_id
                          ORDER BY r.id DESC LIMIT ?""", (a.n,)):
        dur = (r["ended"] or time.time()) - r["started"]
        ne = c.execute("SELECT COUNT(*), COALESCE(SUM(count),0) FROM errors WHERE run_id=?", (r["id"],)).fetchone()
        print(f"run {r['id']:4} {fmt_t(r['started'])} {r['kind']:6} setup {r['setup_id']} #{r['seq']} {r['gpu']}/{r['profile']}@{r['build']} "
              f"{dur:7.0f}s {r['status']:11} furthest={r['max_phase']:15} {r['end_reason'] or ''}  [{ne[0]} distinct warnings/errors, {ne[1]} total]")


def cmd_show(a):
    c = db()
    r = c.execute("SELECT * FROM runs WHERE id=?", (a.run,)).fetchone()
    s = c.execute("SELECT * FROM setups WHERE id=?", (r["setup_id"],)).fetchone()
    print(dict(r)); print("setup", dict(s))
    print("phases:")
    for p in c.execute("SELECT * FROM phases WHERE run_id=? ORDER BY t", (a.run,)):
        print(f"  {p['t']:8.1f}s {p['phase']:15} {p['detail']}")
    print("errors (distinct, by count):")
    for e in c.execute("SELECT * FROM errors WHERE run_id=? ORDER BY count DESC LIMIT 30", (a.run,)):
        print(f"  {e['count']:6}x {e['level']:5} first {e['first_t']:.0f}s  {e['text'][:200]}")
    for x in c.execute("SELECT * FROM artifacts WHERE run_id=?", (a.run,)):
        print(f"artifact {x['kind']}: {x['path']}")


def cmd_setups(a):
    c = db()
    for s in c.execute("SELECT * FROM setups ORDER BY id"):
        counts = c.execute("SELECT status, COUNT(*) n FROM runs WHERE setup_id=? GROUP BY status", (s["id"],)).fetchall()
        far = c.execute("SELECT max_phase, COUNT(*) n FROM runs WHERE setup_id=? GROUP BY max_phase", (s["id"],)).fetchall()
        print(f"setup {s['id']} {s['runner']} {s['build']} exe {s['exe_sha256'][:12]} {s['gpu']}/{s['profile']} {s['switches']}\n"
              f"   runs: {', '.join(f'{x[0]} {x[1]}' for x in counts) or 'none'};  furthest: {', '.join(f'{x[0]} {x[1]}' for x in far)}")


def main():
    ap = argparse.ArgumentParser()
    sp = ap.add_subparsers(dest="cmd", required=True)
    e = sp.add_parser("enqueue"); e.add_argument("kind", choices=KINDS); e.add_argument("--gpu", default="amd")
    e.add_argument("--profile", default="release"); e.add_argument("--timeout", type=int); e.add_argument("--count", type=int, default=1)
    e.add_argument("--env", action="append", default=[], help="NAME=VALUE for the run"); e.add_argument("args", nargs="*")
    sp.add_parser("daemon"); sp.add_parser("status")
    r = sp.add_parser("runs"); r.add_argument("-n", type=int, default=20)
    s = sp.add_parser("show"); s.add_argument("run", type=int)
    sp.add_parser("setups")
    a = ap.parse_args()
    {"enqueue": cmd_enqueue, "daemon": cmd_daemon, "status": cmd_status, "runs": cmd_runs, "show": cmd_show, "setups": cmd_setups}[a.cmd](a)


if __name__ == "__main__":
    main()
