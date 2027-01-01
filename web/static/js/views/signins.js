// Sign-in attempts: who tried to get in, from where and when, for the last
// 30 days. The server says what is worth telling (an address kept out, the
// right password without the two-step code, a new device): until it is seen
// there is a dot on the Settings button and a page on top of Settings, and a
// card tells about it once on every device. The page is always in Account.

import { h, icon, openSheet, tile } from '../ui.js';
import { get, post } from '../api.js';
import { state } from '../state.js';
import { locale, t } from '../i18n.js';
import * as motion from '../motion.js';
import { deviceName, sheetHeader } from './security.js';
import { changePassword } from './settings/account.js';

const RECHECK = 60 * 1000;
const WHILE_OPEN = 5 * 60 * 1000;
const KEY = 'signinsTold';

let lastCheck = 0;
let card = null;

const fresh = () => (state.signins || []).filter((e) => e.new);
export const newSignins = () => fresh().length;

// The dot on the Settings button follows this event.
function setSignins(events) {
  state.signins = events;
  if (card && !newSignins()) hideCard(card);
  document.dispatchEvent(new CustomEvent('signinstatus'));
}

function told() {
  try { return Number(localStorage.getItem(KEY)) || 0; } catch { return 0; }
}

function setTold() {
  try { localStorage.setItem(KEY, String(Math.max(told(), ...(state.signins || []).map((e) => e.id)))); } catch { /* private mode */ }
}

// checkSignins runs when the app opens, when it comes back to the foreground
// (at most once a minute) and every 5 minutes while it stays on screen.
export async function checkSignins({ force = false } = {}) {
  if (!state.me || (!force && Date.now() - lastCheck < RECHECK)) return;
  lastCheck = Date.now();
  let r;
  try { r = await get('/api/me/signins'); } catch { return; }
  setSignins(r.events);
  if (fresh().some((e) => e.id > told())) showCard();
}

setInterval(() => { if (document.visibilityState === 'visible') checkSignins(); }, WHILE_OPEN);

// ---- card ----

function hideCard(el) {
  if (card === el) card = null;
  motion.toastOut(el).then(() => el.remove());
}

// The most serious news, in two short lines.
function headline() {
  const list = fresh();
  if (list.some((e) => e.kind === 'code')) return [t('Change your password'), t('Someone else knows it')];
  const device = list.find((e) => e.kind === 'device');
  if (device) return [t('New device'), deviceName(device.user_agent).name];
  return [t('Sign-in attempts'), wrongPasswords(list.reduce((n, e) => n + e.count, 0))];
}

function showCard() {
  if (card) card.remove();
  const [title, text] = headline();
  const el = h('div', { class: 'update-card signin-card', role: 'status' },
    tile('o-shield-check', 'rose', 'sm'),
    h('div', { class: 'flex-1 min-w-0' },
      h('div', { class: 'font-semibold truncate', text: title }),
      h('div', { class: 'text-[0.8125rem] text-muted truncate', text })),
    h('button', { class: 'update-card-btn', type: 'button', text: t('View'), onclick: () => { hideCard(el); openSignins(); } }),
    h('button', {
      class: 'icon-btn update-card-close', type: 'button', 'aria-label': t('Close'), title: t('Close'),
      onclick: () => { setTold(); hideCard(el); },
    }, icon('o-x-mark', 'w-5 h-5')));
  card = el;
  document.getElementById('toasts').prepend(el);
  motion.toastIn(el);
}

// ---- page ----

const wrongPasswords = (n) => (n === 1 ? t('1 wrong password') : t('{0} wrong passwords', n));

const time = new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' });
const day = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'long' });
function when(ts) {
  const d = new Date(ts * 1000);
  const back = new Date();
  const same = () => d.toDateString() === back.toDateString();
  if (same()) return t('Today at {0}', time.format(d));
  back.setDate(back.getDate() - 1);
  if (same()) return t('Yesterday at {0}', time.format(d));
  return t('{0} at {1}', day.format(d), time.format(d));
}

function eventRow(e) {
  let pic = ['o-lock-closed', 'plain'];
  let title = wrongPasswords(e.count);
  let note = '';
  if (e.kind === 'code') {
    pic = ['o-key', 'rose'];
    title = e.count ? t('Right password, wrong code') : t('Right password, no code');
  } else if (e.kind === 'device') {
    const d = deviceName(e.user_agent);
    pic = [d.kind === 'phone' ? 'o-device-phone-mobile' : d.kind === 'tablet' ? 'o-device-tablet' : 'o-computer-desktop', 'mint'];
    title = t('New device: {0}', d.name);
    note = t(', signed in');
  } else if (e.stopped) {
    pic = ['o-no-symbol', e.stopped > 60 ? 'rose' : 'sunset'];
    note = e.stopped > 60 ? t(', kept out for 24 hours') : t(', kept out for 15 minutes');
  }
  return h('div', { class: 'row-btn px-3 py-2.5 w-full text-left signin-event', dataset: { kind: e.kind } },
    tile(...pic, 'sm'),
    h('span', { class: 'flex-1 min-w-0' },
      h('span', { class: 'block text-[1rem]', text: title }),
      h('span', { class: 'block text-[0.8125rem] text-muted truncate', text: e.ip }),
      h('span', { class: 'block text-[0.8125rem] text-muted', text: when(e.last_at) + note })));
}

// What to do about it, on top: calm unless somebody has the password.
function summary(events, reload) {
  const box = (cls, ic, title, text, ...buttons) => h('div', { class: 'group signin-summary' },
    h('div', { class: 'px-4 py-3 flex flex-col gap-3' },
      h('div', { class: 'flex items-center gap-2 font-semibold ' + cls }, icon(ic, 'w-5 h-5 flex-none'), h('span', { text: title })),
      h('div', { class: 'text-[0.9375rem] text-muted', text }), ...buttons));
  const change = () => h('button', { class: 'btn btn-primary w-full', onclick: async () => { await changePassword(); reload(); } },
    icon('o-key', 'w-5 h-5'), t('Change password'));

  const code = events.find((e) => e.kind === 'code' && !e.handled);
  if (code) {
    return box('text-danger', 'o-exclamation-triangle', t('Someone knows your password'),
      t('{0}, from {1}: the right password, but not the right two-step code. They did not get in. If it wasn\'t you, change the password now.', when(code.last_at), code.ip),
      change(),
      h('button', { class: 'btn btn-plain w-full', onclick: async () => {
        try { await post('/api/me/signins/mine'); } finally { reload(); }
      } }, t('It was me')));
  }
  if (events.some((e) => e.kind === 'device' && e.new)) {
    return box('', 'o-exclamation-triangle', t('A new device signed in'),
      t('If you don\'t recognize it, change the password: all the other devices will be signed out.'), change());
  }
  return box('', 'o-shield-check', events.some((e) => e.kind === 'device' && e.alert) ? t('Your sign-in is protected') : t('Nobody got in'),
    t('Whoever insists is stopped automatically. Your devices keep working.'));
}

// signinsView: the page, filled (and its news marked as seen) by show().
export function signinsView() {
  const el = h('div', { class: 'flex flex-col gap-3' });
  const show = async () => {
    let events;
    try { events = (await get('/api/me/signins')).events; } catch (e) {
      el.replaceChildren(h('div', { class: 'group' }, h('div', { class: 'px-4 py-3 text-muted', text: e.message })));
      return;
    }
    const part = (label, list) => (list.length
      ? [h('div', { class: 'group-label', text: label }), h('div', { class: 'group' }, ...list.map(eventRow))] : []);
    const old = events.filter((e) => !e.new);
    el.replaceChildren(summary(events, show),
      ...part(t('New|sign-ins'), events.filter((e) => e.new)),
      ...part(t('Last 30 days'), old),
      ...(events.length ? [] : [h('p', { class: 'text-[0.9375rem] text-muted px-1', text: t('No attempts in the last 30 days.') })]));
    setSignins(events);
    setTold();
    if (card) hideCard(card);
    if (!newSignins()) return;
    try { await post('/api/me/signins/seen', { up_to: Math.max(...events.map((e) => e.id)) }); } catch { return; }
    setSignins(events.map((e) => ({ ...e, new: false })));
  };
  return { el, show };
}

export function openSignins() {
  const ref = {};
  const view = signinsView();
  view.show();
  ref.sheet = openSheet(h('div', { class: 'min-h-full' }, sheetHeader(t('Sign-in attempts'), ref),
    h('div', { class: 'px-4 pb-10' }, view.el)), { full: true, wide: true });
}
