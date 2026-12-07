// Sound effects: short tones made on the fly with Web Audio, no files.
// They are off by default and belong to the device (prefs). On the iPhone
// the audio session is "ambient": the silent switch mutes them and music
// playing in another app goes on.
//
// play() is called only for actions the person takes: never for articles
// marked as read while scrolling or when an article is opened.

import { getPrefs } from './prefs.js';
import { t } from './i18n.js';

export const VOLUMES = [[30, t('Low|volume')], [60, t('Medium|volume')], [90, t('High|volume')]];

let ctx = null;
let master = null;
let noiseBuf = null;
// The context can no longer be trusted: the app went to the background,
// iOS interrupted the audio (a call, Siri, another app, the voice of
// Listen) or the clock stopped. iOS may then leave it "interrupted" for
// good, or say "running" and play nothing: a new one is made instead.
let stale = false;
let lastCheck = 0;
const lastPlayed = {};

function enabled() {
  return getPrefs().sounds === true;
}

function volume() {
  const v = Number(getPrefs().sound_volume);
  return Math.min(100, Math.max(0, Number.isFinite(v) ? v : 60));
}

function drop() {
  const old = ctx;
  ctx = null;
  master = null;
  stale = false;
  if (old) old.close().catch(() => {});
}

function build() {
  const AC = window.AudioContext || window.webkitAudioContext;
  if (!AC) return false;
  try { if (navigator.audioSession) navigator.audioSession.type = 'ambient'; } catch (e) { /* not supported */ }
  ctx = new AC();
  master = ctx.createGain();
  // The sounds peak near full scale at "High": a limiter keeps two of
  // them played together from clipping.
  const limiter = ctx.createDynamicsCompressor();
  limiter.threshold.value = -3;
  limiter.knee.value = 0;
  limiter.ratio.value = 20;
  limiter.attack.value = 0.001;
  limiter.release.value = 0.1;
  master.connect(limiter).connect(ctx.destination);
  if (!noiseBuf || noiseBuf.sampleRate !== ctx.sampleRate) {
    noiseBuf = ctx.createBuffer(1, ctx.sampleRate, ctx.sampleRate);
    const d = noiseBuf.getChannelData(0);
    for (let i = 0; i < d.length; i++) d[i] = Math.random() * 2 - 1;
  }
  ctx.onstatechange = () => {
    // "interrupted" is Safari's own state: it rarely comes back by itself.
    if (ctx && ctx.state === 'interrupted') stale = true;
  };
  return true;
}

function audio() {
  if (ctx && (stale || ctx.state === 'interrupted' || ctx.state === 'closed')) drop();
  if (!ctx && !build()) return null;
  if (ctx.state !== 'running') ctx.resume().catch(() => {});
  // High (90) is full level, Medium about -5 dB, Low about -12 dB.
  master.gain.value = Math.min(1, (volume() / 90) ** 1.3);
  return ctx;
}

// A context that says "running" but whose clock does not move plays
// nothing: checked now and then after a tap, it is made again at the next one.
function check() {
  const now = performance.now();
  if (!ctx || now - lastCheck < 5000) return;
  lastCheck = now;
  const c = ctx;
  const t0 = c.currentTime;
  setTimeout(() => {
    if (c === ctx && c.state === 'running' && c.currentTime === t0) stale = true;
  }, 400);
}

// Browsers start audio only from a tap or a key. Every tap (touchend and
// click count as one on iOS, pointerdown does not) makes sure the audio is
// awake, so a sound that follows a wait (new articles after a refresh) can
// play too. A context gone stale is replaced here, inside the tap.
function wake(e) {
  if (!enabled()) return;
  // A finger's pointerdown is not a tap yet: its touchend is.
  if (e.type === 'pointerdown' && e.pointerType !== 'mouse') return;
  if (!ctx || stale || ctx.state !== 'running') audio();
  check();
}
['pointerdown', 'touchend', 'click', 'keydown'].forEach((type) => {
  window.addEventListener(type, wake, { capture: true, passive: true });
});

// To the background: let the audio go, and start afresh on return.
function away() {
  if (!ctx) return;
  stale = true;
  ctx.suspend().catch(() => {});
}
document.addEventListener('visibilitychange', () => {
  if (document.visibilityState === 'hidden') away();
});
window.addEventListener('pagehide', away);

// The voice of Listen takes the iPhone's audio over: the sounds start
// afresh after it.
export function reset() {
  if (ctx) stale = true;
}

// A tone with a quick attack and an exponential decay.
function tone({ f, f2, at = 0, dur = 0.15, type = 'sine', g = 0.3, attack = 0.004 }) {
  const t = ctx.currentTime + 0.01 + at;
  const o = ctx.createOscillator();
  const v = ctx.createGain();
  o.type = type;
  o.frequency.setValueAtTime(f, t);
  if (f2) o.frequency.exponentialRampToValueAtTime(f2, t + dur);
  v.gain.setValueAtTime(0.0001, t);
  v.gain.exponentialRampToValueAtTime(g, t + attack);
  v.gain.exponentialRampToValueAtTime(0.0001, t + dur);
  o.connect(v).connect(master);
  o.start(t);
  o.stop(t + dur + 0.05);
}

// Filtered noise, the filter sweeping from f to f2.
function noise({ at = 0, dur = 0.1, type = 'bandpass', f = 2000, f2, q = 1, g = 0.3, attack = 0.003 }) {
  const t = ctx.currentTime + 0.01 + at;
  const s = ctx.createBufferSource();
  const flt = ctx.createBiquadFilter();
  const v = ctx.createGain();
  s.buffer = noiseBuf;
  flt.type = type;
  flt.Q.value = q;
  flt.frequency.setValueAtTime(f, t);
  if (f2) flt.frequency.exponentialRampToValueAtTime(f2, t + dur);
  v.gain.setValueAtTime(0.0001, t);
  v.gain.exponentialRampToValueAtTime(g, t + attack);
  v.gain.exponentialRampToValueAtTime(0.0001, t + dur);
  s.connect(flt).connect(v).connect(master);
  s.start(t);
  s.stop(t + dur + 0.05);
}

const SOUNDS = {
  // A gesture reached the point where letting go acts (pull to refresh,
  // pull up to mark all as read, a row swiped far enough): a dry tick, the
  // sound of the iPhone's selection feedback.
  tick() {
    noise({ dur: 0.022, type: 'highpass', f: 3200, q: 0.7, g: 1.1, attack: 0.0008 });
    tone({ f: 2600, f2: 2200, dur: 0.018, g: 0.2, attack: 0.0008 });
  },
  // Something was added (a feed, a page in Read later): two quick soft
  // notes going up (G5, C6).
  done() {
    [[783.99, 0], [1046.5, 0.07]].forEach(([f, at]) => tone({ f, at, dur: 0.22, type: 'triangle', g: 0.7, attack: 0.004 }));
  },
  // A long press opened a menu: a slightly fuller, lower click.
  press() {
    noise({ dur: 0.03, f: 1500, q: 1.2, g: 2, attack: 0.0008 });
    tone({ f: 420, f2: 300, dur: 0.045, type: 'triangle', g: 0.8, attack: 0.001 });
  },
  // New articles after a refresh: a soft bell arpeggio (E5, G5, C6).
  refresh() {
    [659.25, 783.99, 1046.5].forEach((f, i) => tone({ f, at: i * 0.07, dur: 0.38, type: 'triangle', g: 0.8, attack: 0.006 }));
  },
  // Starred: a small crystal bell.
  star() {
    [[2093, 0.66, 0.6], [2093 * 2.76, 0.18, 0.3], [2093 * 5.4, 0.07, 0.15]].forEach(([f, g, dur]) => tone({ f, g, dur, attack: 0.002 }));
  },
  // Marked as read: a short falling drop.
  read() {
    tone({ f: 1200, f2: 900, dur: 0.08, g: 0.9, attack: 0.002 });
  },
  // Everything marked as read: a rising swoosh.
  allread() {
    noise({ dur: 0.34, f: 400, f2: 4200, q: 1, g: 3, attack: 0.08 });
  },
  // Something failed: two soft low thumps (a triangle wave, so that phone
  // speakers, which play almost nothing under 200 Hz, still let them through).
  error() {
    tone({ f: 180, f2: 90, dur: 0.12, type: 'triangle', g: 0.85, attack: 0.002 });
    tone({ f: 180, f2: 90, at: 0.13, dur: 0.12, type: 'triangle', g: 0.85, attack: 0.002 });
  },
};

export const NAMES = Object.keys(SOUNDS);

// play makes the named sound, if sounds are on. force plays it anyway
// (the preview in the settings).
export function play(name, { force = false } = {}) {
  if (!force && !enabled()) return;
  const fn = SOUNDS[name];
  if (!fn) return;
  // The same sound twice in a few milliseconds (several rows at once) is one.
  const now = performance.now();
  if (now - (lastPlayed[name] || 0) < 80) return;
  lastPlayed[name] = now;
  try {
    if (!audio()) return;
    fn();
  } catch (e) { /* audio unavailable: stay silent */ }
}
