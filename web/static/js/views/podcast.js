// Podcasts: the audio file of an episode plays in the reader. A card at the
// top of the article starts it; a small player floats over the article like
// the one of Listen: speed, back 15 s, play and pause, forward 30 s, the time
// and a bar to move in the episode. The lock screen and Control Center get
// the controls too (Media Session). Where the episode was left is kept on
// the server, so it goes on from there on any device. At the end the
// episode is forgotten and, with "Continuous listening", the next article
// of the list plays if it is an episode as well.
//
// The audio comes straight from the podcast's site, not through the server:
// episodes are tens of megabytes.

import { api } from '../api.js';
import { t } from '../i18n.js';
import { getPrefs, setPref } from '../prefs.js';
import { h, icon } from '../ui.js';
import * as sounds from '../sounds.js';
import * as motion from '../motion.js';
import { RATES, continuous, rateLabel, stopListening } from './listen.js';

const SAVE_EVERY = 10000; // ms between saves of the time while playing
const END_SLACK = 20;     // seconds from the end that count as finished

let audio = null;   // one <audio> for the whole app
let player = null;  // { a, el, pane, playBtn, rateBtn, where, seek, ... }
let autoplayNext = 0; // id of the article to start as soon as it opens
let saveTimer = 0;

export const isEpisode = (a) => !!(a && a.audio_url);
export const playing = () => !!(player && audio && !audio.paused);

// "1:02:05", "12:03"
export function clock(secs) {
  const s = Math.max(0, Math.floor(secs || 0));
  const hh = Math.floor(s / 3600), mm = Math.floor((s % 3600) / 60), ss = s % 60;
  const pad = (n) => String(n).padStart(2, '0');
  return hh ? `${hh}:${pad(mm)}:${pad(ss)}` : `${mm}:${pad(ss)}`;
}

// "45 min", "1 h 5 min": the length shown in the list.
export function lengthLabel(secs) {
  if (!secs) return '';
  const m = Math.max(1, Math.round(secs / 60));
  return m < 60 ? t('{0} min', m) : (m % 60 ? t('{0} h {1} min', Math.floor(m / 60), m % 60) : t('{0} h', m / 60));
}

const rate = () => {
  const r = Number(getPrefs().podcast_rate);
  return RATES.includes(r) ? r : 1;
};
const startAt = (a) => (a.position && a.progress > 0 && a.position.t) || 0;
const duration = (a) => (audio && isFinite(audio.duration) && audio.duration > 0 ? audio.duration : a.audio_duration || 0);

// The card at the top of an episode: picture, length (or where it was
// left) and the button that plays it. ctx: { pane, next, openNext }.
export function episodeCard(a, ctx) {
  const at = startAt(a);
  const mine = player && player.a.id === a.id;
  const label = mine ? t('Playing') : at ? t('Resume from {0}', clock(at)) : t('Play the episode');
  const len = lengthLabel(a.audio_duration);
  const btn = h('button', { class: 'btn btn-primary episode-play', type: 'button', onclick: () => play(a, ctx) },
    icon(mine ? 's-pause' : 's-play', 'w-5 h-5'), h('span', { text: label }));
  if (mine) btn.onclick = () => toggle();
  return h('div', { class: 'episode-card' },
    a.thumbnail ? h('img', { class: 'episode-art', src: a.thumbnail, alt: '' }) : h('div', { class: 'episode-art none' }, icon('x-headphones', 'w-8 h-8')),
    h('div', { class: 'episode-info' },
      h('div', { class: 'episode-kind' }, icon('x-headphones', 'w-4 h-4'), h('span', { text: len ? t('Episode · {0}', len) : t('Episode') })),
      btn));
}

// The article that just opened was asked to play (the next episode of
// continuous listening).
export function wantsAutoplay(a) {
  if (!a || autoplayNext !== a.id) return false;
  autoplayNext = 0;
  return true;
}

// play(a, ctx) starts the episode of article a, from where it was left.
export function play(a, ctx) {
  if (!isEpisode(a)) return;
  if (player && player.a.id === a.id) { toggle(); return; }
  stopEpisode();
  stopListening();
  if (!audio) {
    audio = new Audio();
    audio.preload = 'metadata';
    audio.addEventListener('timeupdate', paint);
    audio.addEventListener('durationchange', paint);
    audio.addEventListener('play', () => { paint(); keepSaving(); });
    audio.addEventListener('pause', () => { paint(); save(); clearInterval(saveTimer); });
    audio.addEventListener('ended', ended);
    audio.addEventListener('error', () => {
      if (!player || !audio.src) return;
      player.where.textContent = t('Not available');
      player.playBtn.disabled = true;
    });
  }
  const p = { a, pane: ctx.pane, next: ctx.next, openNext: ctx.openNext, sent: '' };
  player = p;
  audio.src = a.audio_url;
  audio.playbackRate = rate();
  const at = startAt(a);
  if (at) {
    // Some browsers refuse a time before the file's length is known.
    try { audio.currentTime = at; } catch (e) { /* set below */ }
    audio.addEventListener('loadedmetadata', () => { if (player === p && audio.currentTime < at - 1) audio.currentTime = at; }, { once: true });
  }
  build(p);
  mediaSession(a);
  audio.play().catch(() => paint());
  paint();
}

function build(p) {
  const btn = (name, label, fn, cls = 'listen-btn') => h('button', { class: cls, type: 'button', 'aria-label': label, title: label, onclick: fn }, icon(name, 'w-6 h-6'));
  p.back = btn('x-back-15', t('Back 15 seconds'), () => skip(-15));
  p.fwd = btn('x-forward-30', t('Forward 30 seconds'), () => skip(30));
  p.playBtn = h('button', { class: 'listen-btn listen-play', type: 'button', onclick: () => toggle() });
  p.rateBtn = h('button', {
    class: 'listen-rate', type: 'button', 'aria-label': t('Speed'), title: t('Speed'),
    onclick: () => {
      const r = RATES[(RATES.indexOf(rate()) + 1) % RATES.length];
      setPref('podcast_rate', r);
      audio.playbackRate = r;
      paint();
    },
  });
  p.where = h('div', { class: 'listen-where episode-where', 'aria-live': 'off' });
  p.seek = h('input', { class: 'episode-seek', type: 'range', min: '0', max: '1000', value: '0', step: '1', 'aria-label': t('Position in the episode') });
  p.seek.addEventListener('input', () => {
    const d = duration(p.a);
    if (d) { audio.currentTime = (Number(p.seek.value) / 1000) * d; paint(); }
  });
  p.seek.addEventListener('change', () => save());
  const close = btn('o-x-mark', t('Stop the episode'), () => stopEpisode());
  close.querySelector('svg').setAttribute('class', 'w-5 h-5');
  p.el = h('div', { class: 'listen-bar episode-bar glass', role: 'region', 'aria-label': t('Episode') },
    h('div', { class: 'episode-line' }, p.seek),
    p.rateBtn, p.back, p.playBtn, p.fwd, p.where, close);
  p.pane.append(p.el);
  p.pane.classList.add('is-listening');
  motion.toastIn(p.el);
}

function paint() {
  const p = player;
  if (!p || !audio) return;
  const on = !audio.paused;
  p.playBtn.replaceChildren(icon(on ? 's-pause' : 's-play', 'w-6 h-6'));
  p.playBtn.setAttribute('aria-label', on ? t('Pause') : t('Play'));
  p.rateBtn.textContent = rateLabel(rate());
  const d = duration(p.a);
  p.where.textContent = d ? `${clock(audio.currentTime)} / ${clock(d)}` : clock(audio.currentTime);
  if (document.activeElement !== p.seek) p.seek.value = d ? String(Math.round(audio.currentTime / d * 1000)) : '0';
  p.seek.style.setProperty('--fill', `${Number(p.seek.value) / 10}%`);
  p.seek.setAttribute('aria-valuetext', p.where.textContent);
  // The card's button follows the player.
  const card = p.pane.querySelector('.episode-play');
  if (card) {
    card.replaceChildren(icon(on ? 's-pause' : 's-play', 'w-5 h-5'), h('span', { text: on ? t('Pause') : t('Play') }));
    card.onclick = () => toggle();
  }
  if ('mediaSession' in navigator && d && navigator.mediaSession.setPositionState) {
    try { navigator.mediaSession.setPositionState({ duration: d, position: Math.min(audio.currentTime, d), playbackRate: audio.playbackRate }); } catch (e) { /* ignore */ }
  }
}

function toggle() {
  if (!player || !audio) return;
  if (audio.paused) audio.play().catch(() => paint());
  else audio.pause();
}

function skip(d) {
  if (!player || !audio) return;
  const max = duration(player.a) || Infinity;
  audio.currentTime = Math.min(Math.max(audio.currentTime + d, 0), max);
  paint();
  save();
}

function keepSaving() {
  clearInterval(saveTimer);
  saveTimer = setInterval(save, SAVE_EVERY);
}

// save sends the time of the episode (or forgets it near the end).
function save(final) {
  const p = player;
  if (!p || !audio) return;
  const d = duration(p.a);
  const now = audio.currentTime || 0;
  let position = null, progress = 0;
  if (now >= 5 && !(d && now >= d - END_SLACK)) {
    position = { b: 0, o: 0, p: d ? Math.min(now / d, 1) : 0, t: Math.round(now) };
    progress = d ? Math.min(Math.max(Math.round(now / d * 100), 1), 99) : 1;
  }
  if (!position && !p.a.progress && !p.sent) return;
  const key = JSON.stringify([position && position.t, progress]);
  if (key === p.sent && !final) return;
  p.sent = key;
  p.a.position = position;
  p.a.progress = progress;
  if (progressFn) progressFn(p.a, progress);
  api('PUT', `/api/articles/${p.a.id}/position`, { position, progress }, { raw: true, keepalive: true }).catch(() => {});
}

// onProgress(fn): fn(article, progress) after each save, for the list.
let progressFn = null;
export function onProgress(fn) { progressFn = fn; }

function ended() {
  const p = player;
  if (!p) return;
  save(true);
  const next = continuous() && p.next ? p.next() : null;
  if (next && (next.audio || isEpisode(next)) && p.openNext) {
    autoplayNext = next.id;
    stopEpisode({ keepAudio: true });
    p.openNext();
    return;
  }
  stopEpisode();
}

// stopEpisode closes the player, keeping the time where it stopped.
export function stopEpisode({ keepAudio = false } = {}) {
  const p = player;
  if (!p) return;
  save(true);
  clearInterval(saveTimer);
  player = null;
  if (audio && !keepAudio) {
    audio.pause();
    audio.removeAttribute('src');
    audio.load();
    sounds.reset();
  }
  if ('mediaSession' in navigator) navigator.mediaSession.metadata = null;
  p.pane.classList.remove('is-listening');
  motion.toastOut(p.el).then(() => p.el.remove());
  const card = p.pane.querySelector('.episode-play');
  if (card) {
    card.replaceChildren(icon('s-play', 'w-5 h-5'), h('span', { text: startAt(p.a) ? t('Resume from {0}', clock(startAt(p.a))) : t('Play the episode') }));
    card.onclick = () => play(p.a, p);
  }
}

// episodeOf: the article whose episode is in the player, or null.
export const episodeOf = () => (player ? player.a : null);

function mediaSession(a) {
  if (!('mediaSession' in navigator)) return;
  const ms = navigator.mediaSession;
  try {
    ms.metadata = new MediaMetadata({
      title: a.title, artist: a.feed_title || '', album: a.feed_title || '',
      artwork: a.thumbnail ? [{ src: new URL(a.thumbnail, location.href).href, sizes: '512x512' }] : [],
    });
  } catch (e) { /* ignore */ }
  const set = (action, fn) => { try { ms.setActionHandler(action, fn); } catch (e) { /* not supported */ } };
  set('play', () => toggle());
  set('pause', () => toggle());
  set('seekbackward', (d) => skip(-((d && d.seekOffset) || 15)));
  set('seekforward', (d) => skip((d && d.seekOffset) || 30));
  set('seekto', (d) => { if (audio && d && isFinite(d.seekTime)) { audio.currentTime = d.seekTime; paint(); save(); } });
  set('stop', () => stopEpisode());
}

// Leaving the app: the time is kept now (the app may never come back).
document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'hidden') save(); });
window.addEventListener('pagehide', () => save(true));
