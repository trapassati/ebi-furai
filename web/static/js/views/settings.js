// Settings: a list of sections, each one a page (built in views/settings/).
//
// Wide windows (the desktop, an iPad held sideways) show the list on the
// left and one page at a time on the right. Narrow ones (the iPhone, an
// iPad upright or in Split View) work like the Settings app of iOS: the
// list first, a page slides in from the right, "‹ Settings" or a swipe from
// the left edge goes back.

import { t } from '../i18n.js';
import { api } from '../api.js';
import { state } from '../state.js';
import { h, icon, openSheet, setPageHost, showError, tile, toast } from '../ui.js';
import * as motion from '../motion.js';
import { canInstall, showInstallHint } from '../install.js';
import { openAbout } from './about.js';
import { openApps } from './apps.js';
import { openSaveHelp } from './saved.js';
import { autoUpdateControls, updateDetails } from './update.js';
import { failingCount, openFeedHealth } from './health.js';
import { openFilters } from './filters.js';
import { openSessions } from './security.js';
import { newSignins, openSignins, signinsView } from './signins.js';
import { showShortcuts } from '../shortcuts.js';
import { isDesk } from '../desk.js';
import { pageRow, rowButton, section } from './settings/parts.js';
import { appearanceControls, soundControls } from './settings/appearance.js';
import { notifyControls } from './settings/notifications.js';
import { offlineControls } from './settings/offline.js';
import { listenControls, readingControls } from './settings/reading.js';
import { adControls } from './settings/adfilter.js';
import { backupControls } from './settings/backups.js';
import { websubControls } from './settings/websub.js';
import { statsControls } from './settings/stats.js';
import { changePassword, exportOPML, logout, twoFactorRow } from './settings/account.js';
import { createUser, loadUsers } from './settings/admin.js';

let lastPage = 'appearance'; // the page shown last in a wide window

// Wide enough for the list and a page side by side: the desktop, and an
// iPad held sideways (not in Split View).
const sideBySide = () => isDesk() || (window.innerWidth >= 1000 && window.innerHeight >= 600);

const subLabel = (text) => h('div', { class: 'group-label', text });
const note = (text) => h('div', { class: 'text-[0.8125rem] text-muted px-1', text });

export function openSettings(ctx) {
  const me = state.me;
  const admin = me.user.is_admin;
  const usersBox = h('div', { class: 'group' });

  const fileInput = h('input', { type: 'file', accept: '.opml,.xml,text/xml,application/xml,text/x-opml', class: 'hidden' });
  fileInput.addEventListener('change', async () => {
    const file = fileInput.files && fileInput.files[0];
    fileInput.value = '';
    if (!file) return;
    const fd = new FormData();
    fd.append('file', file);
    try {
      const r = await api('POST', '/api/opml', fd);
      toast(t('Imported {0} feeds', r.added) + (r.skipped ? t(', {0} already there', r.skipped) : '') + (r.invalid ? t(', {0} not valid', r.invalid) : ''));
      await ctx.afterSourcesChanged();
      setTimeout(() => ctx.reloadSources(), 8000); // first fetches run in background
    } catch (e) { showError(e); }
  });

  const failing = failingCount();
  const signins = signinsView();
  const desktopKeys = window.matchMedia('(hover: hover) and (pointer: fine)').matches || navigator.keyboard;

  // The pages, in the order of the list; group puts them in the same box.
  // A page with children lists them as rows and opens them one level down.
  const stats = { id: 'stats', label: t('Statistics'), icon: 'o-chart-bar', tone: 'mint', body: () => [statsControls()] };
  const adminPages = admin ? [
    { id: 'users', label: t('Users'), icon: 'o-users', tone: 'indigo', body: () => [usersBox,
      h('button', { class: 'btn btn-primary w-full mt-4', onclick: () => createUser(usersBox) }, icon('o-user-plus', 'w-5 h-5'), t('New user'))] },
    { id: 'backup', label: t('Data and backups'), icon: 'o-circle-stack', tone: 'mint', body: () => [backupControls()] },
    { id: 'ads', label: t('Ad filter'), icon: 'o-no-symbol', tone: 'sunset', body: () => [adControls(true)] },
    { id: 'websub', label: t('Real time'), icon: 'o-bolt', tone: 'sunset', body: () => [websubControls()] },
    // Only where the server can update itself.
    ...(state.selfUpdate ? [{ id: 'updates', label: t('Updates'), icon: 'o-sparkles', tone: 'aurora', body: () => [autoUpdateControls()] }] : []),
  ] : [];
  const childRows = (list) => h('div', { class: 'group' }, ...list.map((c) => pageRow(c, () => go(c.id))));
  const pages = [
    { id: 'account', group: 'me', label: 'Account', icon: 'o-user-circle', tone: 'indigo', body: () => [
      h('div', { class: 'group' },
        rowButton('o-key', 'sky', t('Change password'), changePassword),
        twoFactorRow(),
        rowButton('o-device-phone-mobile', 'indigo', t('Connected devices'), openSessions),
        rowButton('o-shield-check', 'rose', t('Sign-in attempts'), openSignins)),
      h('div', { class: 'group mt-6' },
        rowButton('o-arrow-right-start-on-rectangle', 'rose', t('Sign out'), logout, 'text-danger'))] },
    // Only while there is something not seen yet; it is always in Account.
    newSignins() ? { id: 'signins', group: 'signins', label: t('Sign-in attempts'), icon: 'o-shield-check', tone: 'rose', badge: String(newSignins()),
      body: () => [signins.el], onShow: () => signins.show() } : null,
    // Stays until the server runs the new version.
    state.update ? { id: 'update', group: 'update', label: t('Update'), icon: 'o-sparkles', tone: 'aurora', detail: state.update.latest, badge: '1',
      body: () => [updateDetails(state.update)] } : null,
    { id: 'appearance', group: 'device', label: t('Appearance'), icon: 'o-swatch', tone: 'aurora', body: () => [
      appearanceControls(),
      subLabel(t('Sounds')),
      h('div', { class: 'flex flex-col gap-3 settings-sounds' }, note(t('They only apply to this device.')), soundControls())] },
    { id: 'reading', group: 'device', label: t('Reading'), icon: 'o-newspaper', tone: 'sky', body: () => [
      readingControls(),
      subLabel(t('Listen')), listenControls(),
      subLabel('Offline'), offlineControls(),
      // Administrators change the ad filter in its own page.
      admin ? null : subLabel(t('Ads')), admin ? null : adControls(false)] },
    { id: 'notifications', group: 'device', label: t('Notifications'), icon: 'o-bell', tone: 'rose', body: () => [notifyControls()] },
    { id: 'feeds', group: 'sources', label: t('Feeds'), icon: 'o-rss', tone: 'sunset', detail: failing ? String(failing) : '', children: [stats], body: () => [
      h('div', { class: 'group' },
        rowButton('o-exclamation-triangle', failing ? 'rose' : 'mint',
          failing ? t('Feed health: {0} with problems', failing) : t('Feed health'), openFeedHealth),
        pageRow(stats, () => go('stats')),
        rowButton('o-funnel', 'indigo', t('Keyword filters'), () => openFilters())),
      h('div', { class: 'group mt-6' },
        rowButton('o-arrow-up-tray', 'mint', t('Import OPML'), () => fileInput.click()),
        rowButton('o-arrow-down-tray', 'sunset', t('Export OPML'), exportOPML)),
      fileInput] },
    { id: 'apps', group: 'sources', label: t('Apps and integrations'), icon: 'o-squares-2x2', tone: 'indigo', body: () => [
      h('div', { class: 'group' },
        rowButton('o-squares-2x2', 'sunset', t('Reeder and other apps'), openApps),
        rowButton('o-bookmark', 'rose', t('Save for later'), openSaveHelp),
        canInstall() ? rowButton('o-plus', 'indigo', t('Add to Home Screen'), () => { sheet.close(); setTimeout(showInstallHint, 350); }) : null)] },
    admin ? { id: 'admin', group: 'admin', label: t('Administration'), icon: 'o-shield-check', tone: 'mint', children: adminPages, body: () => [childRows(adminPages)] } : null,
    { id: 'about', group: 'about', label: t('About'), icon: 'o-information-circle', tone: 'plain', body: () => [
      h('div', { class: 'group' },
        desktopKeys ? rowButton('o-command-line', 'plain', t('Keyboard shortcuts'), showShortcuts) : null,
        rowButton('o-information-circle', 'plain', t('About Ebi Furai'), openAbout))] },
  ].filter(Boolean);
  for (const p of pages) for (const c of p.children || []) c.parent = p;
  const all = pages.flatMap((p) => [p, ...(p.children || [])]);
  // go(id) opens a page in the layout on screen (set by wide and narrow).
  let go = () => {};
  // Each page is built once and moved between the layouts.
  for (const p of all) p.el = section(p.label, p.icon, p.tone, ...p.body());
  const byId = Object.fromEntries(all.map((p) => [p.id, p]));
  const version = () => h('div', { class: 'text-center text-[0.75rem] text-muted pt-8', text: t('{0}, version {1}', me.app_name, me.version) });
  const role = me.user.is_admin ? t('Administrator') : t('User');

  // The list of pages grouped in boxes, with the account on top (narrow).
  const pageList = () => {
    const boxes = [];
    let box = null, group = '';
    for (const p of pages) {
      if (p.id === 'account') continue;
      if (p.group !== group) {
        group = p.group;
        box = h('div', { class: 'group mt-6' });
        boxes.push(box);
      }
      box.append(pageRow(p, () => go(p.id)));
    }
    const card = h('button', { class: 'row-btn settings-me px-3 py-3', dataset: { page: 'account' }, onclick: () => go('account') },
      tile('o-user-circle', 'aurora'),
      h('span', { class: 'flex-1 min-w-0 text-left' },
        h('span', { class: 'block text-[1.0625rem] font-semibold truncate', text: me.user.username }),
        h('span', { class: 'block text-[0.8125rem] text-muted', text: `${role} · ${t('Password, devices, sign out')}` })),
      icon('o-chevron-right', 'w-4 h-4 text-faint'));
    return h('div', { class: 'px-4 pt-2 pb-6 settings-list' }, h('div', { class: 'group' }, card), ...boxes, version());
  };

  const root = h('div', { class: 'settings-root' });
  let sheet;
  let mode = '';
  // host: how the layout on screen shows a window opened from a page.
  let host = null;

  // A window opened from a page (Feed health, Connected devices, About…)
  // becomes a page one level down, like Statistics: its own title bar gives
  // way to the settings' one, and "‹" goes back to the page it came from.
  const pushWindow = (content) => {
    const titleEl = content.querySelector('.sheet-title');
    const label = titleEl ? titleEl.textContent : '';
    const head = titleEl && titleEl.parentElement;
    if (head) {
      head.classList.add('hidden');
      // the page already has its margins
      for (const el of [head.parentElement, ...head.parentElement.children]) el.classList.remove('px-4', 'px-5');
    }
    let resolve;
    const done = new Promise((r) => { resolve = r; });
    const entry = { label, resolve: () => { if (!entry.closed) { entry.closed = true; resolve(); } }, closed: false,
      el: h('div', { class: 'settings-section settings-pushed' }, h('div', { class: 'group-label', text: label }), content) };
    host.push(entry);
    return { el: entry.el, done, close: () => { if (!entry.closed && host) host.remove(entry); } };
  };

  // ---- wide: the list on the left, a page on the right ----
  const wide = () => {
    const header = h('div', { class: 'flex items-center px-2 h-14 bg-bg z-10 settings-head' },
      h('div', { class: 'w-20' }),
      h('div', { class: 'flex-1 text-center sheet-title', text: t('Settings') }),
      h('button', { class: 'icon-btn on w-20 font-semibold text-[1.0625rem]', onclick: () => sheet.close(), text: t('Done') }));
    const page = h('div', { class: 'settings-page' });
    const nav = h('nav', { class: 'settings-nav', 'aria-label': t('Settings') });
    const items = [];
    let group = '';
    for (const p of pages) {
      if (p.group !== group) {
        if (group) nav.append(h('div', { class: 'settings-nav-gap' }));
        group = p.group;
      }
      const item = h('button', { type: 'button', class: 'settings-nav-item', dataset: { page: p.id }, onclick: () => show(p.id) },
        tile(p.icon, p.tone, isDesk() ? 'xs' : 'sm'), h('span', { class: 'flex-1 truncate', text: p.id === 'account' ? me.user.username : p.label }),
        p.badge || p.detail ? h('span', { class: 'settings-nav-badge', text: p.badge || p.detail }) : null);
      if (p.id === 'account') item.title = 'Account';
      items.push(item);
      nav.append(item);
    }
    // trail: the page shown and the ones below it, each {label, el}; a
    // window opened from a page (pushed) adds one on top.
    let trail = [];
    const render = (dir = 1) => {
      const topEntry = trail[trail.length - 1];
      const under = trail[trail.length - 2];
      // A page one level down has a way back to the one below, above its title.
      page.replaceChildren(...(under ? [h('button', { type: 'button', class: 'icon-btn on settings-up', onclick: () => pop() },
        icon('o-chevron-left', 'w-5 h-5 flex-none'), h('span', { class: 'truncate', text: under.label }))] : []), topEntry.el);
      page.scrollTop = 0;
      if (motion.enabled()) window.gsap.fromTo([...page.children], { opacity: 0, x: 10 * dir }, { opacity: 1, x: 0, duration: 0.22, ease: 'power2.out', clearProps: 'transform' });
    };
    const drop = (n) => { while (trail.length > n) { const e = trail.pop(); if (e.resolve) e.resolve(); } };
    const pop = () => { if (trail.length < 2) return false; drop(trail.length - 1); render(-1); return true; };
    const show = (id) => {
      const p = byId[id];
      const top = p.parent || p;
      lastPage = id;
      items.forEach((b) => { const on = b.dataset.page === top.id; b.classList.toggle('on', on); b.setAttribute('aria-current', on ? 'page' : 'false'); });
      drop(0);
      trail = p.parent ? [p.parent, p] : [p];
      render(0);
      if (p.onShow) p.onShow();
    };
    host = {
      push: (entry) => { trail.push(entry); render(); },
      remove: (entry) => { const i = trail.indexOf(entry); if (i > 0) { drop(i); render(-1); } },
      back: pop,
      clear: () => drop(trail.filter((e) => !e.resolve).length),
    };
    go = show;
    nav.append(h('div', { class: 'flex-1' }), version());
    root.className = 'settings-root wide';
    root.replaceChildren(header, h('div', { class: 'settings-split' }, nav, page));
    show(byId[lastPage] ? lastPage : 'appearance');
  };

  // ---- narrow: the list, and pages slide in over it, one per level ----
  const narrow = () => {
    const backLabel = h('span', { class: 'truncate', text: t('Settings') });
    const back = h('button', { class: 'icon-btn on justify-self-start min-w-0 max-w-full font-medium text-[1.0625rem] settings-back invisible', type: 'button' },
      icon('o-chevron-left', 'w-5 h-5 flex-none'), backLabel);
    const title = h('div', { class: 'text-center sheet-title truncate min-w-0', text: t('Settings') });
    const header = h('div', { class: 'settings-bar px-2 h-14 bg-bg z-10 settings-head' },
      back, title,
      h('button', { class: 'icon-btn on justify-self-end pr-2 font-semibold text-[1.0625rem]', onclick: () => sheet.close(), text: t('Done') }));
    const stack = h('div', { class: 'settings-stack' });
    const listView = h('div', { class: 'settings-view' });
    // views: the list, then one view per open page; labels: their titles.
    const views = [listView];
    const labels = [t('Settings')];
    let busy = false;
    const gsap = motion.enabled() ? window.gsap : null;

    // The back button shows the page below only when its name fits whole,
    // as iOS does: "‹ Impostazi…" reads worse than the chevron alone.
    const fitBack = () => {
      backLabel.hidden = false;
      // Measured to the fraction: a third of a pixel too much cuts it already.
      const text = document.createRange();
      text.selectNodeContents(backLabel);
      backLabel.hidden = text.getBoundingClientRect().width > backLabel.getBoundingClientRect().width + 0.05;
    };
    const fade = (el, text) => {
      const set = () => { el.textContent = text; if (el === backLabel) { back.setAttribute('aria-label', text); fitBack(); } };
      if (!gsap) { set(); return; }
      gsap.to(el, { opacity: 0, duration: 0.1, ease: 'none', onComplete: () => { set(); gsap.to(el, { opacity: 1, duration: 0.18, ease: 'none' }); } });
    };
    const heads = () => {
      const n = views.length;
      fade(title, labels[n - 1]);
      if (n > 1) fade(backLabel, labels[n - 2]);
      back.classList.toggle('invisible', n === 1);
    };
    // entries[i]: what views[i] shows ({label, el, resolve} for a window
    // opened from a page).
    const entries = [null];
    const openView = (entry) => {
      const under = views[views.length - 1];
      const view = h('div', { class: 'settings-view settings-pageview' }, h('div', { class: 'px-4 pb-8' }, entry.el));
      views.push(view); labels.push(entry.label); entries.push(entry);
      stack.append(view);
      heads();
      if (gsap) {
        busy = true;
        gsap.fromTo(view, { xPercent: 100 }, { xPercent: 0, duration: 0.42, ease: 'power3.out', onComplete: () => { busy = false; } });
        gsap.fromTo(under, { xPercent: 0, opacity: 1 }, { xPercent: -28, opacity: 0.4, duration: 0.42, ease: 'power3.out', onComplete: () => under.classList.add('hidden') });
        if (views.length === 2) gsap.fromTo(back, { opacity: 0, x: 12 }, { opacity: 1, x: 0, duration: 0.3, delay: 0.08 });
      } else under.classList.add('hidden');
    };
    const open = (id) => {
      if (busy) return;
      openView(byId[id]);
      if (byId[id].onShow) byId[id].onShow();
    };
    go = open;
    // close: back one level, from where a swipe left the page (0..1).
    const close = (from = 0) => {
      if (views.length < 2) return;
      const view = views.pop(); labels.pop();
      const entry = entries.pop();
      if (entry && entry.resolve) entry.resolve();
      const under = views[views.length - 1];
      under.classList.remove('hidden');
      heads();
      const done = () => view.remove();
      if (gsap) {
        if (views.length === 1) gsap.to(back, { opacity: 0, duration: 0.15, clearProps: 'opacity' });
        gsap.fromTo(view, { xPercent: from * 100 }, { xPercent: 100, duration: 0.34, ease: 'power3.out', onComplete: done });
        gsap.fromTo(under, { xPercent: -28 * (1 - from), opacity: 0.4 + 0.6 * from }, { xPercent: 0, opacity: 1, duration: 0.34, ease: 'power3.out', clearProps: 'transform,opacity' });
      } else done();
    };
    back.addEventListener('click', () => close());
    host = {
      push: openView,
      remove: (entry) => { const i = entries.indexOf(entry); if (i > 0) while (entries.length > i) close(); },
      back: () => { if (views.length < 2) return false; close(); return true; },
      clear: () => entries.forEach((e) => { if (e && e.resolve) e.resolve(); }),
    };

    // Swipe from the left edge of the window to go back.
    let x0 = 0, y0 = 0, dx = 0, t0 = 0, track = '', width = 1;
    const pair = () => [views[views.length - 1], views[views.length - 2]];
    stack.addEventListener('touchstart', (e) => {
      track = '';
      if (views.length < 2 || busy || e.touches.length !== 1) return;
      const r = stack.getBoundingClientRect();
      x0 = e.touches[0].clientX; y0 = e.touches[0].clientY;
      if (x0 - r.left > 28) return;
      width = r.width; dx = 0; t0 = e.timeStamp; track = 'maybe';
    }, { passive: true });
    stack.addEventListener('touchmove', (e) => {
      if (!track) return;
      const mx = e.touches[0].clientX - x0, my = e.touches[0].clientY - y0;
      if (track === 'maybe') {
        if (Math.abs(mx) < 8 && Math.abs(my) < 8) return;
        if (mx <= 0 || Math.abs(my) > Math.abs(mx)) { track = ''; return; }
        track = 'swipe';
        pair()[1].classList.remove('hidden');
      }
      if (e.cancelable) e.preventDefault();
      dx = Math.max(0, mx);
      const f = Math.min(dx / width, 1);
      const [top, under] = pair();
      top.style.transform = `translateX(${dx}px)`;
      under.style.transform = `translateX(${-28 * (1 - f)}%)`;
      under.style.opacity = String(0.4 + 0.6 * f);
    }, { passive: false });
    const end = (e) => {
      if (track !== 'swipe') { track = ''; return; }
      track = '';
      const f = Math.min(dx / width, 1);
      const fast = dx / Math.max(e.timeStamp - t0, 1) > 0.5;
      const [top, under] = pair();
      top.style.transform = '';
      if (f > 0.35 || fast) { close(f); return; }
      const hide = () => under.classList.add('hidden');
      if (gsap) {
        gsap.fromTo(top, { x: dx }, { x: 0, duration: 0.28, ease: 'power3.out', clearProps: 'transform' });
        gsap.fromTo(under, { xPercent: -28 * (1 - f), opacity: 0.4 + 0.6 * f }, { xPercent: -28, opacity: 0.4, duration: 0.28, ease: 'power3.out', onComplete: hide });
      } else { under.style.transform = ''; under.style.opacity = ''; hide(); }
    };
    stack.addEventListener('touchend', end);
    stack.addEventListener('touchcancel', end);

    listView.append(pageList());
    stack.append(listView);
    root.className = 'settings-root narrow';
    root.replaceChildren(header, stack);
  };

  const layout = () => {
    const next = sideBySide() ? 'wide' : 'narrow';
    if (next === mode) return;
    if (host) host.clear();
    mode = next;
    if (mode === 'wide') wide(); else narrow();
  };
  layout();
  sheet = openSheet(root, { full: true, wide: true, cls: 'settings-sheet' });
  setPageHost({ sheet: sheet.el, push: pushWindow, back: () => !!host && host.back() });
  // Turning the iPad or entering Split View changes the layout.
  const onResize = () => layout();
  window.addEventListener('resize', onResize);
  document.addEventListener('deskchange', onResize);
  // Seen: the number goes away, the page stays until Settings is closed.
  const onSignins = () => { if (!newSignins()) root.querySelectorAll('[data-page=signins] .settings-nav-badge').forEach((b) => b.remove()); };
  document.addEventListener('signinstatus', onSignins);
  sheet.done.then(() => {
    window.removeEventListener('resize', onResize); document.removeEventListener('deskchange', onResize);
    document.removeEventListener('signinstatus', onSignins);
    setPageHost(null);
    if (host) host.clear();
  });
  if (admin) loadUsers(usersBox);
}
