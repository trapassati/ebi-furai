// "Listen": the article read aloud by the device's own voice (Web Speech),
// paragraph by paragraph. A small player floats over the article: back and
// forward by a paragraph, play and pause, the speed. The paragraph being
// read is highlighted and kept in view, with a short pause between
// paragraphs. At the end the player goes on to the next article of the
// list ("Continuous listening", on by default) or closes.
//
// Speech is one utterance per sentence group: long utterances stop
// halfway in some browsers. Pause cancels and remembers the place, since
// speechSynthesis.pause() is unreliable on several platforms.

import { t } from '../i18n.js';
import { getPrefs, setPref } from '../prefs.js';
import { h, icon } from '../ui.js';
import * as sounds from '../sounds.js';
import * as motion from '../motion.js';

export const RATES = [0.75, 1, 1.25, 1.5, 1.75, 2];
// Silence after a paragraph, and after the title or a heading (ms at 1×).
const GAP = 450;
const GAP_HEADING = 800;
// How long "Next: …" stays before the next article starts.
const HANDOFF = 2500;
const BLOCKS = 'p, h1, h2, h3, h4, h5, h6, li, blockquote, figcaption, dt, dd, td, .listen-run';
const CONTAINERS = 'div, section, article, main, aside, header, footer';
const BLOCK_TAGS = /^(P|H[1-6]|UL|OL|LI|DL|DT|DD|BLOCKQUOTE|FIGURE|FIGCAPTION|TABLE|PRE|DIV|SECTION|ARTICLE|MAIN|ASIDE|HEADER|FOOTER|HR|IMG|PICTURE|VIDEO|IFRAME)$/;
const MAX_CHUNK = 220;

let player = null; // { el, scroller, items, i, chunk, playing, lang, voice, ... }
let handoff = null; // the player waiting for the next article to open

export const supported = () => 'speechSynthesis' in window && 'SpeechSynthesisUtterance' in window;

export function listening() {
  return !!player;
}

// ---- the text ----

// A rough guess of the article's language from its most common words, so
// that an English article is not read by an Italian voice.
const STOP = {
  it: ['il', 'di', 'che', 'e', 'la', 'per', 'non', 'un', 'una', 'del', 'della', 'sono', 'con', 'gli', 'nel'],
  en: ['the', 'of', 'and', 'to', 'is', 'that', 'for', 'it', 'with', 'are', 'this', 'was', 'on', 'be', 'you'],
  fr: ['le', 'les', 'des', 'et', 'est', 'une', 'pour', 'dans', 'que', 'qui', 'pas', 'sur', 'du', 'au', 'avec'],
  de: ['der', 'die', 'und', 'das', 'ist', 'nicht', 'mit', 'ein', 'eine', 'zu', 'den', 'von', 'auf', 'sich', 'auch'],
  es: ['el', 'los', 'las', 'que', 'y', 'es', 'por', 'una', 'para', 'con', 'del', 'como', 'pero', 'más', 'se'],
};

export function guessLang(text, fallback) {
  const words = text.toLowerCase().match(/\p{L}+/gu) || [];
  if (words.length < 8) return fallback;
  let best = fallback;
  let top = 0;
  for (const [lang, list] of Object.entries(STOP)) {
    const set = new Set(list);
    let n = 0;
    for (const w of words) if (set.has(w)) n++;
    if (n > top) { top = n; best = lang; }
  }
  return top >= 3 ? best : fallback;
}

// Text that sits loose in the article (not in a paragraph: some feeds send
// plain text with <br>) is wrapped in inline spans, which leave the layout
// as it is, so that it can be read and highlighted too.
function wrapRuns(container) {
  let run = [];
  const flush = () => {
    if (run.some((n) => n.textContent.trim())) {
      const span = document.createElement('span');
      span.className = 'listen-run';
      run[0].before(span);
      span.append(...run);
    }
    run = [];
  };
  for (const n of [...container.childNodes]) {
    if (n.nodeType === 1 && BLOCK_TAGS.test(n.tagName)) flush();
    else if (n.nodeType === 1 && n.tagName === 'BR' && run.length && n.nextSibling && n.nextSibling.nodeName === 'BR') { flush(); }
    else if (n.nodeType === 1 || n.nodeType === 3) run.push(n);
  }
  flush();
}

// The blocks to read, in order: the title, then the text of the article.
// Nested blocks (a paragraph in a list item) are read once, by the inner one.
function blocks(wrap) {
  const out = [];
  const title = wrap.querySelector('.reader-title');
  if (title && title.textContent.trim()) out.push(title);
  const body = wrap.querySelector('.article-body');
  if (!body) return out;
  if (!body.querySelector('.listen-run')) {
    wrapRuns(body);
    body.querySelectorAll(CONTAINERS).forEach(wrapRuns);
  }
  for (const el of body.querySelectorAll(BLOCKS)) {
    if (el.querySelector(BLOCKS)) continue;
    if (el.closest('pre, figure:not(:has(figcaption)), .hidden')) continue;
    if (!el.textContent.trim()) continue;
    out.push(el);
  }
  return out;
}

// Splits a paragraph into pieces of a few sentences.
function chunks(text) {
  const clean = text.replace(/\s+/g, ' ').trim();
  if (clean.length <= MAX_CHUNK) return [clean];
  const sentences = clean.match(/[^.!?…;:]+[.!?…;:]*\s*/g) || [clean];
  const out = [];
  let cur = '';
  for (const s of sentences) {
    if (cur && (cur + s).length > MAX_CHUNK) { out.push(cur.trim()); cur = ''; }
    if (s.length > MAX_CHUNK * 2) {
      for (let i = 0; i < s.length; i += MAX_CHUNK) out.push(s.slice(i, i + MAX_CHUNK));
    } else cur += s;
  }
  if (cur.trim()) out.push(cur.trim());
  return out;
}

// ---- the voice ----

// The languages a voice can be chosen for, as guessLang names them.
export const LANGS = Object.keys(STOP);

// Joke and retro voices (Apple's "Eloquence" and novelty voices: Grandma,
// Rocko, Zarvox...) are never picked by themselves: they are still in the
// list of the settings for whoever wants them.
const ODD_URI = /eloquence|speech\.synthesis\.voice|novelty/i;
const ODD_NAME = /^(Albert|Bad News|Bahh|Bells|Boing|Bubbles|Cellos|Good News|Jester|Organ|Superstar|Trinoids|Whisper|Wobble|Zarvox|Eddy|Flo|Grandma|Grandpa|Reed|Rocko|Sandy|Shelley)\b/i;

export function oddVoice(v) {
  return ODD_URI.test(v.voiceURI || '') || ODD_NAME.test(v.name || '');
}

// "premium", "enhanced" or "": Apple puts the quality in the voice's URI
// (com.apple.voice.premium.it-IT.Federica), other systems in the name.
export function voiceQuality(v) {
  const s = (v.voiceURI || '') + ' ' + (v.name || '');
  if (/premium|neural|natural/i.test(s)) return 'premium';
  if (/enhanced|siri/i.test(s)) return 'enhanced';
  return '';
}

export function voicesFor(lang) {
  if (!supported()) return [];
  return speechSynthesis.getVoices().filter((v) => v.lang && v.lang.toLowerCase().replace('_', '-').startsWith(lang));
}

// The best voice the device has for a language: the one chosen in the
// settings if it is still there, otherwise the best sounding one.
export function pickVoice(lang, { chosen = true } = {}) {
  const voices = voicesFor(lang);
  if (!voices.length) return null;
  const want = chosen && (getPrefs().listen_voices || {})[lang];
  if (want) {
    const v = voices.find((x) => x.voiceURI === want);
    if (v) return v;
  }
  const region = { it: 'it-it', en: 'en-us', fr: 'fr-fr', de: 'de-de', es: 'es-es' }[lang];
  const score = (v) => (oddVoice(v) ? -10 : 0)
    + ({ premium: 6, enhanced: 4 }[voiceQuality(v)] || 0)
    + (v.lang.toLowerCase().replace('_', '-') === region ? 1 : 0)
    + (v.localService ? 2 : 0) + (v.default ? 1 : 0);
  return voices.slice().sort((a, b) => score(b) - score(a))[0];
}

// The voices arrive late in some browsers, and iOS does not always say when
// (no "voiceschanged"): fn runs when the event comes, while the list keeps
// changing in the first seconds, and when the app comes back to the screen
// (a voice downloaded in the iPhone settings meanwhile).
export function onVoicesChange(fn) {
  if (!supported()) return () => {};
  let count = speechSynthesis.getVoices().length;
  const check = () => {
    const n = speechSynthesis.getVoices().length;
    if (n !== count) { count = n; fn(); }
  };
  const onEvent = () => { count = speechSynthesis.getVoices().length; fn(); };
  let tries = 0;
  const poll = () => {
    clearInterval(timer);
    tries = 0;
    timer = setInterval(() => { check(); if (++tries > 30) clearInterval(timer); }, 300);
  };
  let timer = 0;
  poll();
  const onVisible = () => { if (document.visibilityState === 'visible') poll(); };
  speechSynthesis.addEventListener?.('voiceschanged', onEvent);
  document.addEventListener('visibilitychange', onVisible);
  return () => {
    clearInterval(timer);
    speechSynthesis.removeEventListener?.('voiceschanged', onEvent);
    document.removeEventListener('visibilitychange', onVisible);
  };
}

// A few words in the chosen voice, from the settings.
const SAMPLE = {
  it: 'Ciao! Così leggerò gli articoli in italiano.',
  en: 'Hello! This is how I will read articles in English.',
  fr: 'Bonjour ! Voici comment je lirai les articles en français.',
  de: 'Hallo! So lese ich Artikel auf Deutsch vor.',
  es: '¡Hola! Así leeré los artículos en español.',
};

export function tryVoice(lang, voice) {
  if (!supported()) return;
  if (player) stopListening();
  speechSynthesis.cancel();
  const u = new SpeechSynthesisUtterance(SAMPLE[lang] || SAMPLE.en);
  u.lang = voice ? voice.lang : lang;
  if (voice) u.voice = voice;
  u.rate = rate();
  speechSynthesis.speak(u);
}

export function continuous() {
  return getPrefs().listen_continue !== false;
}

export function rate() {
  const r = Number(getPrefs().listen_rate);
  return RATES.includes(r) ? r : 1;
}

export function rateLabel(r) {
  return new Intl.NumberFormat(document.documentElement.lang || undefined).format(r) + '×';
}

// ---- the screen ----

// iOS stops the voice when the screen locks, and a page cannot avoid it: the
// screen is kept on while the article is read, and only then. Where that is
// not possible (an old system, low power mode) it turns off as usual.
let screenLock = null;
let asking = false;

async function keepScreenOn() {
  const wanted = () => !!player && player.playing && document.visibilityState === 'visible';
  if (!wanted()) {
    const lock = screenLock;
    screenLock = null;
    if (lock) lock.release().catch(() => {});
    return;
  }
  if (asking || (screenLock && !screenLock.released) || !navigator.wakeLock) return;
  asking = true;
  try { screenLock = await navigator.wakeLock.request('screen'); } catch (e) { /* refused: as usual */ }
  asking = false;
  // Paused or closed while the system was answering.
  if (screenLock && !wanted()) keepScreenOn();
}

// ---- speaking ----

function speakCurrent() {
  const p = player;
  if (!p) return;
  const item = p.items[p.i];
  if (!item) { stopListening(); return; }
  p.pieces = p.pieces || chunks(item.textContent);
  const text = p.pieces[p.chunk];
  if (!text) { next(); return; }
  highlight();
  const u = new SpeechSynthesisUtterance(text);
  u.lang = p.lang;
  if (p.voice) u.voice = p.voice;
  u.rate = rate();
  const my = ++p.token;
  u.onend = () => {
    if (!player || player !== p || my !== p.token || !p.playing) return;
    p.chunk++;
    if (p.chunk < p.pieces.length) speakCurrent();
    else next();
  };
  u.onerror = (e) => {
    if (!player || player !== p || my !== p.token) return;
    if (e.error === 'interrupted' || e.error === 'canceled') return;
    setPlaying(false);
  };
  speechSynthesis.speak(u);
}

function next() {
  const p = player;
  const done = p.items[p.i];
  p.i++;
  p.chunk = 0;
  p.pieces = null;
  if (p.i >= p.items.length) { finished(); return; }
  // A short silence, longer after the title or a heading.
  const gap = (done && /^H[1-6]$/.test(done.tagName) ? GAP_HEADING : GAP) / rate();
  const my = p.token;
  clearTimeout(p.timer);
  p.timer = setTimeout(() => { if (player === p && my === p.token && p.playing) speakCurrent(); }, gap);
}

// The end of the article: on to the next one of the list, if there is one
// and continuous listening is on, after a few seconds showing its title.
function finished() {
  const p = player;
  const nextOne = continuous() && p.next ? p.next() : null;
  if (!nextOne) { stopListening(); return; }
  p.i = p.items.length - 1;
  p.items.forEach((el) => el.classList.remove('speaking'));
  p.waiting = nextOne;
  p.nextTitle.textContent = nextOne.title || t('(untitled)');
  p.nextLine.hidden = false;
  motion.pop(p.nextLine);
  paint();
  const my = p.token;
  clearTimeout(p.timer);
  p.timer = setTimeout(() => { if (player === p && my === p.token && p.playing) goNext(); }, HANDOFF);
}

// Opens the next article; the reader then calls carryOn() with its text.
function goNext() {
  const p = player;
  if (!p || !p.waiting) return;
  clearTimeout(p.timer);
  p.token++;
  handoff = p;
  // If the article does not arrive (an error), the player closes.
  p.timer = setTimeout(() => { if (handoff === p) { handoff = null; stopListening(); } }, 20000);
  p.openNext();
}

// True while the player waits for the next article: the reader keeps it.
export function carryingOn() {
  return !!handoff && handoff === player;
}

// The next article is on screen (or the full text of this one, arrived by
// itself): read it from its title.
export function carryOn(wrap) {
  const p = handoff || player;
  handoff = null;
  if (!p || p !== player) return;
  clearTimeout(p.timer);
  p.items = blocks(wrap);
  if (!p.items.length) { stopListening(); return; }
  p.lang = guessLang(p.items.slice(0, 12).map((e) => e.textContent).join(' '), p.fallback);
  p.voice = pickVoice(p.lang);
  p.i = 0;
  p.chunk = 0;
  p.pieces = null;
  p.waiting = null;
  p.nextLine.hidden = true;
  p.playing = true;
  p.token++;
  paint();
  speechSynthesis.cancel();
  speakCurrent();
}

function jump(d) {
  const p = player;
  if (!p) return;
  clearTimeout(p.timer);
  if (p.waiting) {
    // Waiting for the next article: forward starts it now, back reads the
    // last paragraph again.
    if (d > 0) { p.playing = true; goNext(); return; }
    p.waiting = null;
    p.nextLine.hidden = true;
  }
  const to = Math.min(Math.max(p.i + d, 0), p.items.length - 1);
  // Back at the start of a paragraph already begun: restart it first.
  p.i = d < 0 && p.chunk > 0 ? p.i : to;
  p.chunk = 0;
  p.pieces = null;
  p.token++;
  speechSynthesis.cancel();
  if (p.playing) speakCurrent(); else highlight();
  paint();
}

function setPlaying(on) {
  const p = player;
  if (!p) return;
  p.playing = on;
  p.token++;
  clearTimeout(p.timer);
  speechSynthesis.cancel();
  // Play while "Next: …" waits (it was paused): the next article now.
  if (on && p.waiting) { goNext(); paint(); return; }
  if (on) speakCurrent();
  paint();
}

function highlight() {
  const p = player;
  p.items.forEach((el, i) => el.classList.toggle('speaking', i === p.i));
  const el = p.items[p.i];
  if (!el || p.book()) return;
  // Keep the paragraph in view: a third from the top when it moves away.
  const sc = p.scroller.getBoundingClientRect();
  const r = el.getBoundingClientRect();
  if (r.top < sc.top + 80 || r.bottom > sc.bottom - 160) {
    motion.scrollTo(p.scroller, p.scroller.scrollTop + r.top - sc.top - sc.height / 3);
  }
}

function paint() {
  const p = player;
  if (!p) return;
  keepScreenOn();
  p.playBtn.replaceChildren(icon(p.playing ? 's-pause' : 's-play', 'w-6 h-6'));
  p.playBtn.setAttribute('aria-label', p.playing ? t('Pause') : t('Play'));
  p.prevBtn.disabled = p.i === 0 && p.chunk === 0 && !p.waiting;
  p.nextBtn.disabled = p.i >= p.items.length - 1 && !p.waiting;
  p.rateBtn.textContent = rateLabel(rate());
  p.where.textContent = p.waiting ? t('End') : t('{0} of {1}', p.i + 1, p.items.length);
}

// ---- the player ----

// startListening(pane, scroller, wrap, { book, next, openNext }) reads the
// open article. next() gives the article that follows in the list (or
// null), openNext() opens it.
export function startListening(pane, scroller, wrap, { book = () => false, next: nextArticle = null, openNext = null } = {}) {
  if (!supported()) return;
  if (player) { setPlaying(!player.playing); return; }
  const items = blocks(wrap);
  if (!items.length) return;
  const sample = items.slice(0, 12).map((e) => e.textContent).join(' ');
  const fallback = (document.documentElement.lang || 'it').slice(0, 2);
  const lang = guessLang(sample, fallback);

  const p = { pane, scroller, items, i: 0, chunk: 0, pieces: null, playing: true, token: 0, lang, fallback, voice: null, book, next: nextArticle, openNext, waiting: null, timer: 0 };
  // Start from the paragraph at the top of the screen, if the reader has
  // already scrolled down.
  if (!book()) {
    const top = scroller.getBoundingClientRect().top + 60;
    const first = items.findIndex((el) => el.getBoundingClientRect().bottom > top);
    if (first > 0) p.i = first;
  }
  p.voice = pickVoice(lang);
  if (!p.voice && speechSynthesis.getVoices().length === 0) {
    // Voices not there yet: the system voice for the language reads until
    // they arrive.
    const off = onVoicesChange(() => { if (player !== p) { off(); return; } p.voice = pickVoice(p.lang); if (p.voice) off(); });
  }


  p.prevBtn = h('button', { class: 'listen-btn', type: 'button', 'aria-label': t('Previous paragraph'), title: t('Previous paragraph'), onclick: () => jump(-1) }, icon('o-backward', 'w-5 h-5'));
  p.playBtn = h('button', { class: 'listen-btn listen-play', type: 'button', onclick: () => setPlaying(!p.playing) });
  p.nextBtn = h('button', { class: 'listen-btn', type: 'button', 'aria-label': t('Next paragraph'), title: t('Next paragraph'), onclick: () => jump(1) }, icon('o-forward', 'w-5 h-5'));
  p.rateBtn = h('button', {
    class: 'listen-rate', type: 'button', 'aria-label': t('Speed'), title: t('Speed'),
    onclick: () => {
      const r = RATES[(RATES.indexOf(rate()) + 1) % RATES.length];
      setPref('listen_rate', r);
      // The new speed starts from the sentence being read.
      if (p.playing && !p.waiting) { p.token++; clearTimeout(p.timer); speechSynthesis.cancel(); speakCurrent(); }
      paint();
    },
  });
  p.where = h('div', { class: 'listen-where', 'aria-live': 'polite' });
  const close = h('button', { class: 'listen-btn', type: 'button', 'aria-label': t('Stop listening'), title: t('Stop listening'), onclick: () => stopListening() }, icon('o-x-mark', 'w-5 h-5'));
  // "Next: <title>", above the controls while the next article waits.
  p.nextTitle = h('span', { class: 'listen-next-title' });
  p.nextLine = h('div', { class: 'listen-next', 'aria-live': 'polite', hidden: true },
    h('span', { class: 'listen-next-label', text: t('Next') }), p.nextTitle);
  p.el = h('div', { class: 'listen-bar glass', role: 'region', 'aria-label': t('Listen') },
    p.nextLine, p.rateBtn, p.prevBtn, p.playBtn, p.nextBtn, p.where, close);
  pane.append(p.el);
  pane.classList.add('is-listening');
  motion.toastIn(p.el);
  player = p;
  paint();
  speechSynthesis.cancel();
  speakCurrent();
}

export function stopListening() {
  const p = player;
  if (!p) return;
  player = null;
  keepScreenOn();
  if (handoff === p) handoff = null;
  p.token++;
  clearTimeout(p.timer);
  try { speechSynthesis.cancel(); } catch (e) { /* ignore */ }
  sounds.reset();
  p.items.forEach((el) => el.classList.remove('speaking'));
  p.pane.classList.remove('is-listening');
  motion.toastOut(p.el).then(() => p.el.remove());
}

// Back from the background: iOS stops the voice without telling. The
// player then shows the pause state, to go on from the same paragraph.
// Where the voice went on, the screen is kept on again: the system lets it go
// when the app is hidden.
document.addEventListener('visibilitychange', () => {
  if (document.visibilityState !== 'visible' || !player || !player.playing || player.waiting) return;
  if (!speechSynthesis.speaking) {
    player.playing = false;
    player.chunk = 0;
    player.pieces = null;
    paint();
  }
});
document.addEventListener('visibilitychange', () => keepScreenOn());
window.addEventListener('pagehide', () => stopListening());
