// Reader pane: article content, actions and navigation.

import { dockInBar } from '../desk.js';
import { t } from '../i18n.js';
import { api, get, patch, post } from '../api.js';
import { state, findFeed } from '../state.js';
import { getPrefs, onPrefsChange } from '../prefs.js';
import { centerEmpty, clear, collapsingTitle, emptyBlock, feedIcon, keepPlace, fullDate, h, icon, iconButton, readingMinutes, showError, toast } from '../ui.js';
import { openAppearance } from './settings/appearance.js';
import * as motion from '../motion.js';
import * as sounds from '../sounds.js';
import { enableImageViewer } from './imageviewer.js';
import { snoozeArticle, sourceLabel } from './list.js';
import { carryingOn, carryOn, listening, startListening, stopListening, supported as canListen } from './listen.js';
import { dropLeadingThumb, pauseVideos, playerBlock, videoOf } from '../youtube.js';
import { episodeCard, episodeOf, isEpisode, onProgress, play as playEpisode, stopEpisode, wantsAutoplay } from './podcast.js';

let ctx;
let navDir = 0; // +1 next, -1 previous: direction of the content animation
let navPrev, navNext, pageEl;
let book = false, page = 0, pages = 1, pageStep = 1;
let scroller, wrap, feedTitleEl, prevBtn, nextBtn, toolbar;
let btnRead, btnStar, btnFull;
let req = 0;
let showFull = false;
let loadingFull = false;
let keepListening = false; // the full text arrived by itself while listening

export function mountReader(pane, context) {
  ctx = context;
  feedTitleEl = h('div', { class: 'bar-small-title !text-[0.9375rem]' });
  prevBtn = iconButton('o-chevron-up', t('Previous article'), () => step(-1), { attrs: { 'data-key': 'K' } });
  nextBtn = iconButton('o-chevron-down', t('Next article'), () => step(1), { attrs: { 'data-key': 'J' } });
  const barSlot = h('div', { class: 'bar-slot' });
  const bar = h('header', { class: 'bar' },
    h('div', { class: 'bar-inner' },
      h('button', { class: 'gbtn glass back-reader', 'aria-label': t('Back'), onclick: () => ctx.back('reader') },
        icon('o-chevron-left')),
      h('button', { class: 'gbtn glass sidebar-btn', 'aria-label': t('Show or hide the column'), dataset: { key: 'B' }, onclick: () => ctx.toggleSidebar() },
        icon('x-sidebar')),
      feedTitleEl,
      barSlot,
      h('div', { class: 'gpair glass' }, prevBtn, nextBtn)));

  wrap = h('article', { class: 'reader-wrap' });
  scroller = h('div', { class: 'pane-scroll' }, h('div', { class: 'safe-x' }, wrap));

  const seg = (name, label, fn, key) => h('button', { class: 'seg-btn', 'aria-label': label, dataset: key ? { key } : undefined, onclick: fn }, icon(name));
  // Read and share sit in round buttons at the two ends, the rest in the
  // capsule between them, like the list's bar. "Open on the site" is the
  // article's title.
  btnRead = h('button', { class: 'gbtn glass', 'aria-label': t('Read / unread'), dataset: { key: 'M' }, onclick: toggleRead }, icon('o-check-circle'));
  btnStar = seg('o-star', t('Starred|one'), toggleStar, 'S');
  btnFull = seg('o-document-text', t('Full text'), toggleFull, 'F');
  // Navigation group, shown only when the controls sit on the side
  // (iPhone Duo open): previous/next and the page of the book layout.
  navPrev = seg('o-chevron-up', t('Previous article'), () => step(-1));
  navNext = seg('o-chevron-down', t('Next article'), () => step(1));
  pageEl = h('div', { class: 'book-page', 'aria-live': 'polite' });
  toolbar = h('footer', { class: 'dock' },
    h('div', { class: 'dock-group glass dock-nav' }, navPrev, navNext, pageEl),
    btnRead,
    h('div', { class: 'dock-group wide glass reader-tools' },
      btnStar, btnFull,
      seg('o-clock', t('Remind me later'), () => snoozeArticle(state.article)),
      h('button', { class: 'seg-btn font-semibold text-[1.1875rem]', 'aria-label': t('Appearance'), onclick: openAppearance, text: 'Aa' }),
      canListen() ? seg('o-speaker-wave', t('Listen'), listen, 'L') : null),
    h('button', { class: 'gbtn glass', 'aria-label': t('Share'), onclick: share }, icon('o-arrow-up-on-square')));
  pane.append(bar, scroller);
  dockInBar(pane, toolbar, barSlot);
  motion.smoothScroll(scroller);
  new ResizeObserver(() => { if (emptyEl) centerEmpty(scroller, emptyEl); }).observe(scroller);
  // The feed name joins the bar once the article header scrolls away.
  collapsingTitle(scroller, feedTitleEl, () => 70);
  setupBook();
  keepPlace(scroller, '.reader-title, .article-body > *');
  // The time left in an episode shows in the list too.
  onProgress((a, progress) => {
    const item = state.list.items.find((x) => x.id === a.id);
    ctx.articleChanged(item || a, { progress });
  });
  // The place in a long article is kept a moment after the scroll stops.
  scroller.addEventListener('scroll', () => { clearTimeout(placeTimer); placeTimer = setTimeout(savePlace, 1500); }, { passive: true });
  ['touchstart', 'wheel', 'keydown', 'pointerdown'].forEach((ev) => scroller.addEventListener(ev, () => { userMoved = true; }, { passive: true }));
  showEmptyReader();
}

// A video keeps playing only while its article is on screen: the app
// pauses it when the reader goes away and when the app goes to the
// background.
export function pauseReaderVideo() {
  if (wrap) pauseVideos(wrap);
}
document.addEventListener('visibilitychange', () => {
  if (document.visibilityState === 'hidden') pauseReaderVideo();
});

export function showEmptyReader() {
  savePlace();
  stopListening();
  stopEpisode();
  state.article = null;
  clear(wrap);
  feedTitleEl.textContent = '';
  toolbar.classList.add('hidden');
  prevBtn.disabled = true;
  nextBtn.disabled = true;
  emptyEl = h('div', { class: 'px-8 text-center' },
    ...emptyBlock(h('div', { class: 'empty-art' }, icon('o-newspaper')), t('No article open'), t('Pick one from the list.')));
  wrap.append(emptyEl);
  centerEmpty(scroller, emptyEl);
}
let emptyEl = null;

export async function showArticle(id) {
  savePlace();
  const my = ++req;
  showFull = false;
  pendingPlace = null;
  loadingFull = false;
  updateNav();
  const listItem = state.list.items.find((a) => a.id === id);
  if (listItem) renderHeaderOnly(listItem);
  try {
    const a = await get(`/api/articles/${id}?mark_read=1`);
    if (my !== req) return;
    state.article = a;
    if (listItem && !listItem.read) ctx.articleChanged(listItem, { read: true });
    else ctx.articleChanged(a, {});
    ctx.alsoRead(a.also_read);
    // "Scarica sempre il testo completo": show it straight away; if the
    // server has not got it yet, ask for it now (quietly: on failure the
    // feed's text stays).
    const feed = findFeed(a.feed_id);
    const wantsFull = !!(feed && feed.feed.full_text && a.url && !videoOf(a.url));
    if (wantsFull && a.has_full) showFull = true;
    // Left halfway last time (here or on another device): back to that place,
    // in the same text (the full one, if it was shown).
    if (a.position && a.progress > 0 && longEnough(a)) {
      pendingPlace = a.position;
      if (a.position.full && a.has_full) showFull = true;
    }
    render();
    if (wantsFull && !a.has_full) toggleFull(true);
  } catch (e) {
    if (my !== req) return;
    if (e.status === 0) {
      showEmptyReader();
      clear(wrap).append(h('div', { class: 'pt-[28vh] text-center' },
        h('div', { class: 'empty-art' }, icon('o-arrow-down-tray')),
        h('p', { class: 'text-[1.0625rem] font-medium mb-1', text: t('Article not saved') }),
        h('p', { class: 'text-muted', text: e.message })));
      return;
    }
    showError(e);
    if (e.status === 404) showEmptyReader();
  }
}

function renderHeaderOnly(item) {
  clear(wrap);
  motion.scrollTop(scroller, 0);
  feedTitleEl.textContent = sourceLabel(item);
  wrap.append(h('h1', { class: 'reader-title mt-2', text: item.title }),
    h('div', { class: 'pt-10 flex justify-center text-muted' }, icon('o-arrow-path', 'w-6 h-6 spin')));
}

function render() {
  const a = state.article;
  if (!a) return;
  // Another article, or the full text in place of the feed's, stops the
  // voice; not the next article of continuous listening, read from its title.
  const goOn = carryingOn() || keepListening;
  keepListening = false;
  if (!goOn) stopListening();
  // Another article: the episode playing stops (its time is kept).
  if (episodeOf() && episodeOf().id !== a.id) stopEpisode();
  clear(wrap);
  toolbar.classList.remove('hidden');
  motion.scrollTop(scroller, 0);
  feedTitleEl.textContent = sourceLabel(a);

  const mins = readingMinutes(a.words);
  const meta = h('div', { class: 'text-[0.875rem] text-muted mt-3 mb-7' },
    a.author ? h('span', { class: 'font-medium text-fg', text: a.author }) : null,
    a.author ? h('br') : null,
    fullDate(a.published_orig || a.published_at),
    mins ? h('span', { class: 'reading-time ml-3' }, icon('o-clock'), t('{0} min read', mins)) : null);
  const title = h('h1', { class: 'reader-title mt-2' });
  if (a.url) title.append(h('a', { href: a.url, target: '_blank', rel: 'noopener noreferrer', title: t('Open on the site') }, a.title, icon('o-arrow-top-right-on-square', 'title-link')));
  else title.textContent = a.title;
  wrap.append(
    h('div', { class: 'reader-source mb-4' }, feedIcon(a.feed_id, a.feed_has_icon && !a.saved, sourceLabel(a), 'big'), h('span', { class: 'truncate', text: sourceLabel(a) })),
    title,
    meta);

  // A YouTube video: the player first, in place of the feed's thumbnail.
  const video = videoOf(a.url);
  if (video) wrap.append(playerBlock(a, video));
  // A podcast episode: the card that plays it.
  if (isEpisode(a)) wrap.append(episodeCard(a, episodeCtx()));

  const body = h('div', { class: 'article-body' });
  const html = showFull ? a.full_content : a.content;
  if (html) {
    body.innerHTML = html; // sanitized server-side; CSP blocks scripts
    if (video && !showFull) dropLeadingThumb(body, video);
    body.querySelectorAll('img').forEach((img) => img.addEventListener('error', () => img.remove(), { once: true }));
    enableImageViewer(body);
  } else if (!video) {
    body.append(h('p', { class: 'text-muted', text: t('The feed doesn\'t include the content of this article.') }));
    if (a.url) body.append(h('button', { class: 'btn btn-plain mt-2', onclick: toggleFull, text: t('Load the full text') }));
  }
  wrap.append(body, h('div', { class: 'reader-pad' }));
  page = 0;
  applyBook();
  motion.swapIn(wrap.children, navDir);
  navDir = 0;
  updateToolbar();
  updateNav();
  if (goOn) carryOn(wrap);
  placeSent = placeKey(a);
  const pos = pendingPlace;
  pendingPlace = null;
  if (pos && !goOn) restorePlace(pos);
  // The next episode of continuous listening starts by itself.
  if (wantsAutoplay(a)) playEpisode(a, episodeCtx());
}

function episodeCtx() {
  return {
    pane: scroller.parentElement,
    next: () => {
      const items = state.list.items;
      return items[items.findIndex((x) => x.id === state.articleId) + 1] || null;
    },
    openNext: () => step(1),
  };
}

function updateToolbar() {
  const a = state.article;
  if (!a) return;
  clear(btnRead).append(icon(a.read ? 's-check-circle' : 'o-check-circle', a.read ? 'text-mint' : ''));
  btnRead.setAttribute('aria-label', a.read ? t('Mark as unread') : t('Mark as read'));
  clear(btnStar).append(icon(a.starred ? 's-star' : 'o-star', a.starred ? 'text-star' : ''));
  btnStar.setAttribute('aria-label', a.starred ? t('Remove from starred') : t('Add to starred'));
  clear(btnFull).append(icon(loadingFull ? 'o-arrow-path' : 'o-document-text', loadingFull ? 'spin' : ''));
  btnFull.classList.toggle('on', showFull);
  // A video has no text to download from its page.
  btnFull.disabled = !a.url || (!!videoOf(a.url) && !showFull);
}

function updateNav() {
  const items = state.list.items;
  const i = items.findIndex((x) => x.id === state.articleId);
  prevBtn.disabled = navPrev.disabled = i <= 0;
  nextBtn.disabled = navNext.disabled = i < 0 || i >= items.length - 1;
}

// Called when read/starred changed elsewhere (e.g. swipe in the list).
export function articleStateChanged(id) {
  if (state.article && state.article.id === id) updateToolbar();
  updateNav();
}

// Actions for the keyboard shortcuts.
export const readerActions = {
  next: () => step(1), prev: () => step(-1),
  toggleRead: () => toggleRead(), toggleStar: () => toggleStar(),
  toggleFull: () => toggleFull(), openOriginal: () => openOriginal(),
  listen: () => listen(),
};

function listen() {
  if (!state.article) return;
  stopEpisode();
  startListening(scroller.parentElement, scroller, wrap, {
    book: () => book,
    next: () => {
      const items = state.list.items;
      return items[items.findIndex((x) => x.id === state.articleId) + 1] || null;
    },
    openNext: () => step(1),
  });
}

function step(dir) {
  const items = state.list.items;
  const i = items.findIndex((x) => x.id === state.articleId);
  const next = items[i + dir];
  if (!next) return;
  navDir = dir;
  ctx.openArticle(next.id);
}

async function toggleRead() {
  const a = state.article;
  if (!a) return;
  const value = !a.read;
  if (value) sounds.play('read');
  ctx.articleChanged(a, { read: value });
  motion.pop(btnRead.firstChild);
  try { await patch(`/api/articles/${a.id}`, { read: value }); } catch (e) { ctx.articleChanged(a, { read: !value }); showError(e); }
}

async function toggleStar() {
  const a = state.article;
  if (!a) return;
  const value = !a.starred;
  if (value) sounds.play('star');
  ctx.articleChanged(a, { starred: value });
  motion.pop(btnStar.firstChild);
  try { await patch(`/api/articles/${a.id}`, { starred: value }); } catch (e) { ctx.articleChanged(a, { starred: !value }); showError(e); }
}

// quiet: started by itself (feed option), so errors are not shown.
async function toggleFull(quiet) {
  const a = state.article;
  if (!a || loadingFull || (videoOf(a.url) && !showFull)) return;
  if (showFull) {
    showFull = false;
    render();
    return;
  }
  if (a.has_full) {
    showFull = true;
    render();
    return;
  }
  loadingFull = true;
  updateToolbar();
  const id = a.id;
  try {
    const r = await post(`/api/articles/${id}/fulltext`);
    if (!state.article || state.article.id !== id) return;
    a.full_content = r.full_content;
    a.has_full = true;
    if (r.words) a.words = r.words;
    showFull = true;
    loadingFull = false;
    // Downloaded by itself (feed option) while the voice reads: it goes on
    // with the full text instead of stopping.
    keepListening = quiet === true && listening();
    render();
  } catch (e) {
    loadingFull = false;
    updateToolbar();
    if (quiet !== true) showError(e);
  }
}

function openOriginal() {
  const a = state.article;
  if (a && a.url) window.open(a.url, '_blank', 'noopener');
}

async function share() {
  const a = state.article;
  if (!a || !a.url) return;
  if (navigator.share) {
    try { await navigator.share({ title: a.title, url: a.url }); } catch (e) { /* cancelled */ }
    return;
  }
  try {
    await navigator.clipboard.writeText(a.url);
    toast(t('Link copied'));
  } catch (e) {
    toast(a.url);
  }
}

// ---- the place left in a long article ----
// Saved on the server (paragraph at the top of the screen and how far into
// it), so the article opens there again, on this device or another one.

const MIN_MINUTES = 3;
let pendingPlace = null; // to restore once the article is on screen
let placeSent = '';      // the last place sent for the open article
let userMoved = false;   // the reader scrolled since the place was restored

function longEnough(a) {
  // An episode keeps its time in the episode instead (podcast.js).
  return !isEpisode(a) && readingMinutes(a.words) >= MIN_MINUTES;
}

const bodyBlocks = () => wrap.querySelectorAll('.article-body > *');
// The text under the bar is hidden: the place starts just below it.
function topInset() {
  const bar = scroller.parentElement.querySelector(':scope > .bar');
  const under = bar ? bar.getBoundingClientRect().bottom - scroller.getBoundingClientRect().top : 0;
  return Math.max(parseFloat(getComputedStyle(scroller).paddingTop) || 0, under) + 8;
}

// Where the reader is now: {position, progress}. progress 0: at the start
// (nothing to keep); 100: read to the end.
function currentPlace() {
  const body = wrap.querySelector('.article-body');
  if (!body) return null;
  if (book) {
    const p = pages > 1 ? page / (pages - 1) : 0;
    const progress = page === 0 ? 0 : page >= pages - 1 ? 100 : Math.round(p * 100);
    return { position: { b: 0, o: 0, p, full: showFull }, progress };
  }
  const sc = scroller.getBoundingClientRect();
  const top = sc.top + topInset();
  const range = scroller.scrollHeight - scroller.clientHeight;
  const br = body.getBoundingClientRect();
  if (br.bottom <= sc.bottom + 40) return { position: null, progress: 100 };
  if (scroller.scrollTop < scroller.clientHeight / 2) return { position: null, progress: 0 };
  const blocks = bodyBlocks();
  let b = 0, o = 0;
  for (let i = 0; i < blocks.length; i++) {
    const r = blocks[i].getBoundingClientRect();
    if (r.bottom > top) {
      b = i;
      o = r.height > 0 ? Math.min(Math.max((top - r.top) / r.height, 0), 1) : 0;
      break;
    }
  }
  const seen = br.height > 0 ? (sc.bottom - br.top) / br.height : 0;
  const progress = Math.min(Math.max(Math.round(seen * 100), 1), 99);
  return { position: { b, o: Math.round(o * 1000) / 1000, p: range > 0 ? Math.round(scroller.scrollTop / range * 1000) / 1000 : 0, full: showFull }, progress };
}

let placeTimer = 0;

// The reader is leaving the screen (back to the list on the iPhone): the
// place is taken now, while it can still be measured. Once the pane is
// hidden every size is 0, which would read as "read to the end" and forget it.
export function saveReaderPlace() {
  clearTimeout(placeTimer);
  savePlace();
}

const placeKey = (a) => a ? `${a.id}:${a.progress || 0}:${JSON.stringify(a.position || null)}` : '';

// savePlace sends the place of the open article when it changed. Read to
// the end, or back at the start, a place kept before is forgotten.
function savePlace() {
  const a = state.article;
  if (!a || !longEnough(a) || !wrap.querySelector('.article-body')) return;
  if (!scroller.clientHeight) return; // hidden: nothing to measure
  const cur = currentPlace();
  if (!cur) return;
  let { position, progress } = cur;
  if (progress === 100 || progress === 0 || !position) {
    if (!a.progress) return;
    position = null;
    progress = 0;
  }
  const next = { ...a, position, progress };
  const key = placeKey(next);
  if (key === placeSent) return;
  placeSent = key;
  const item = state.list.items.find((x) => x.id === a.id);
  a.position = position;
  ctx.articleChanged(item || a, { progress });
  api('PUT', `/api/articles/${a.id}/position`, { position, progress }, { raw: true, keepalive: true }).catch(() => {});
}
document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'hidden') savePlace(); });
window.addEventListener('pagehide', () => savePlace());

function restorePlace(pos) {
  const a = state.article;
  if (book) {
    goPage(Math.round((pos.p || 0) * (pages - 1)), false);
  } else {
    const blocks = bodyBlocks();
    const blk = !!pos.full === showFull ? blocks[pos.b] : null;
    const go = () => {
      motion.remeasure(scroller);
      if (blk && blk.isConnected) {
        const r = blk.getBoundingClientRect();
        const sc = scroller.getBoundingClientRect();
        motion.scrollTop(scroller, scroller.scrollTop + r.top - sc.top - topInset() + (pos.o || 0) * r.height);
      } else {
        motion.scrollTop(scroller, (pos.p || 0) * (scroller.scrollHeight - scroller.clientHeight));
      }
    };
    go();
    // Pictures that load afterwards move the text: stay on the paragraph
    // until they are in, or the reader scrolls.
    userMoved = false;
    const body = wrap.querySelector('.article-body');
    if (body) {
      const ro = new ResizeObserver(() => { if (!userMoved && state.article === a) go(); });
      ro.observe(body);
      setTimeout(() => ro.disconnect(), 4000);
    }
  }
  placeSent = placeKey(a);
  toast(t('Back where you left off'), '', {
    icon: 'o-bookmark',
    duration: 5000,
    action: {
      label: t('Back to the top'),
      onClick: () => {
        userMoved = true;
        if (book) goPage(0); else motion.scrollTo(scroller, 0);
      },
    },
  });
}

// ---- book layout (iPhone Duo open, article at full width) ----
// The article flows into two columns per page; pages turn with a swipe,
// a tap on the outer thirds, or the arrow keys.

const BOOK_GAP = 56;

function bookCapable() {
  return getPrefs().book !== false && window.innerHeight <= 700 && window.innerHeight >= 560 && window.innerWidth > window.innerHeight &&
    scroller.clientWidth >= 760 && window.matchMedia('(pointer: coarse)').matches;
}

function applyBook() {
  const on = !!state.article && bookCapable();
  // Keep the reading position across the switch: page fraction <-> scroll fraction.
  const range = scroller.scrollHeight - scroller.clientHeight;
  const frac = book ? (pages > 1 ? page / (pages - 1) : 0) : (range > 0 ? scroller.scrollTop / range : 0);
  const was = book;
  book = on;
  wrap.classList.toggle('book', on);
  if (!on) {
    wrap.style.removeProperty('--book-h');
    pageEl.textContent = '';
    if (was) motion.scrollTop(scroller, frac * (scroller.scrollHeight - scroller.clientHeight));
    return;
  }
  const pad = parseFloat(getComputedStyle(scroller).paddingTop) || 0;
  wrap.style.setProperty('--book-h', Math.max(240, scroller.clientHeight - pad - 28) + 'px');
  motion.scrollTop(scroller, 0);
  pageStep = wrap.clientWidth + BOOK_GAP;
  pages = Math.max(1, Math.ceil((wrap.scrollWidth + BOOK_GAP) / pageStep - 0.01));
  goPage(Math.round(frac * (pages - 1)), false);
}

function goPage(n, animate = true) {
  page = Math.min(Math.max(n, 0), pages - 1);
  const x = page * pageStep;
  if (animate && motion.enabled()) window.gsap.to(wrap, { scrollLeft: x, duration: 0.45, ease: 'power3.out' });
  else wrap.scrollLeft = x;
  pageEl.textContent = pages > 1 ? `${page + 1}/${pages}` : '';
  // Past the first page the article header is gone: show the feed name.
  feedTitleEl.classList.toggle('on', page > 0);
}

function setupBook() {
  let x0 = 0, y0 = 0, t0 = 0;
  wrap.addEventListener('touchstart', (e) => {
    if (!book || e.touches.length !== 1) return;
    x0 = e.touches[0].clientX; y0 = e.touches[0].clientY; t0 = e.timeStamp;
  }, { passive: true });
  wrap.addEventListener('touchend', (e) => {
    if (!book) return;
    const t = e.changedTouches[0];
    const dx = t.clientX - x0, dy = t.clientY - y0;
    if (Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(dy) * 1.5 && e.timeStamp - t0 < 800) {
      goPage(page + (dx < 0 ? 1 : -1));
      if (e.cancelable) e.preventDefault(); // no click after a swipe
    }
  });
  wrap.addEventListener('click', (e) => {
    if (!book || e.target.closest('a, button, video, audio')) return;
    const r = wrap.getBoundingClientRect();
    const x = (e.clientX - r.left) / r.width;
    if (x > 0.7) goPage(page + 1);
    else if (x < 0.3) goPage(page - 1);
  });
  document.addEventListener('keydown', (e) => {
    if (!book || (state.cols === 1 && state.view !== 'reader')) return;
    if (e.target.closest && e.target.closest('input, textarea')) return;
    if (e.key === 'ArrowRight' || e.key === 'PageDown' || e.key === ' ') { e.preventDefault(); goPage(page + 1); }
    else if (e.key === 'ArrowLeft' || e.key === 'PageUp') { e.preventDefault(); goPage(page - 1); }
  });
  // Unfolding, rotating, hiding the list, changing font or size: re-paginate.
  let timer = 0;
  const later = () => { clearTimeout(timer); timer = setTimeout(applyBook, 150); };
  new ResizeObserver(later).observe(scroller);
  onPrefsChange(later);
}
