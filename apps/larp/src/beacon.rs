//! The run's state for watchers outside the process (`tools/bench`): where
//! the title is (starting, its menu or loading screens, building its render
//! phases after the start press, in play) and how far the host pipelines
//! are, from the title's own functions we hook (`hooks.rs`), not from
//! guesses about frame rates.
//!
//! `LARP_BEACON` names a file; four times a second it is replaced
//! (written beside, then renamed) by one JSON object, and every change of
//! phase is also a `state` line in the log. Without the switch nothing is
//! written and the hooks only count.
//!
//! Phases: `starting` (before the first frame posted), `front` (frames
//! posted, no in-game tick in the last half second: menus, loading screens,
//! pause), `building` (inside the render phases' creation after the start
//! press, which waits for every pipeline), `in_game` (the in-game tick ran
//! in the last half second).

use std::sync::atomic::{AtomicBool, AtomicU64, Ordering::Relaxed};
use std::time::{Duration, Instant};

static TICKS: AtomicU64 = AtomicU64::new(0);
static LAST_TICK_US: AtomicU64 = AtomicU64::new(0);
static FRAMES: AtomicU64 = AtomicU64::new(0);
static BUILDING: AtomicBool = AtomicBool::new(false);
static SESSIONS: AtomicU64 = AtomicU64::new(0);
static START: std::sync::OnceLock<Instant> = std::sync::OnceLock::new();

fn now_us() -> u64 {
    START.get_or_init(Instant::now).elapsed().as_micros() as u64
}

/// The in-game tick ran (once per frame of play).
pub fn ingame_tick() {
    TICKS.fetch_add(1, Relaxed);
    LAST_TICK_US.store(now_us().max(1), Relaxed);
}

/// The render thread began a frame.
pub fn frame_posted() {
    FRAMES.fetch_add(1, Relaxed);
}

/// The render phases' creation (after the start press) began or ended.
pub fn building(on: bool) {
    if on {
        SESSIONS.fetch_add(1, Relaxed);
    }
    BUILDING.store(on, Relaxed);
}

fn phase() -> &'static str {
    let last = LAST_TICK_US.load(Relaxed);
    if BUILDING.load(Relaxed) {
        "building"
    } else if last != 0 && now_us().saturating_sub(last) < 500_000 {
        "in_game"
    } else if FRAMES.load(Relaxed) == 0 {
        "starting"
    } else {
        "front"
    }
}

/// Starts the writer thread (call once, before the title runs).
pub fn start() {
    START.get_or_init(Instant::now);
    let path = std::env::var_os("LARP_BEACON").map(std::path::PathBuf::from);
    std::thread::Builder::new()
        .name("larp beacon".into())
        .spawn(move || {
            let mut last_phase = "";
            let (mut ticks_then, mut frames_then, mut then) = (0u64, 0u64, Instant::now());
            loop {
                std::thread::sleep(Duration::from_millis(250));
                let p = phase();
                let [made, loaded, making, waiting] = larp_hle::modules::d3d12x::host_counts();
                if p != last_phase {
                    println!(
                        "state          {p} (t={:.3} s, ticks {}, frames {}, pipelines being made {}, queued {})",
                        now_us() as f64 / 1e6,
                        TICKS.load(Relaxed),
                        FRAMES.load(Relaxed),
                        making,
                        waiting
                    );
                    last_phase = p;
                }
                let Some(path) = &path else { continue };
                let (ticks, frames) = (TICKS.load(Relaxed), FRAMES.load(Relaxed));
                let dt = then.elapsed().as_secs_f64().max(1e-3);
                let json = format!(
                    "{{\"pid\":{},\"t\":{:.3},\"phase\":\"{p}\",\"ticks\":{ticks},\"frames\":{frames},\"tick_hz\":{:.2},\"frame_hz\":{:.2},\"sessions\":{},\"pipelines\":{{\"made\":{made},\"loaded\":{loaded},\"making\":{making},\"queued\":{waiting}}}}}\n",
                    std::process::id(),
                    now_us() as f64 / 1e6,
                    (ticks - ticks_then) as f64 / dt,
                    (frames - frames_then) as f64 / dt,
                    SESSIONS.load(Relaxed),
                );
                (ticks_then, frames_then, then) = (ticks, frames, Instant::now());
                let tmp = path.with_extension("tmp");
                if std::fs::write(&tmp, json).is_ok() {
                    let _ = std::fs::rename(&tmp, path);
                }
            }
        })
        .ok();
}
