// New version of Ebi Furai: the server asks GitHub every 12 hours, and when
// the app is open (at most every 5 minutes). When a newer release is out,
// administrators see a dot on the Settings button and a page in Settings,
// with the release notes and the command to update, until the server is
// updated. A card tells about each release once on every device.
//
// A server installed as a Linux service can also update itself: from a
// button here, or at night if an administrator turned that on (r.self).

import { fullDate, h, icon, openSheet, showError, tile, toast, toggleSwitch } from '../ui.js';
import { get, post, put } from '../api.js';
import { state } from '../state.js';
import { t } from '../i18n.js';
import * as motion from '../motion.js';

const RECHECK = 60 * 1000;
const WHILE_OPEN = 5 * 60 * 1000;
const KEY = 'updateSnoozed';

let lastCheck = 0;
let card = null;

const COMMANDS = {
  docker: 'docker compose pull && docker compose up -d',
  service: 'curl -fsSL https://raw.githubusercontent.com/trapassati/ebi-furai/main/scripts/install.sh | sudo sh',
};

// told: the card of this release was already closed or opened here.
function told(version) {
  try { return JSON.parse(localStorage.getItem(KEY) || '{}').version === version; } catch (e) { return false; }
}

function setTold(version) {
  try { localStorage.setItem(KEY, JSON.stringify({ version })); } catch (e) { /* private mode */ }
}

// The dot on the Settings button follows this event.
function setUpdate(u) {
  state.update = u;
  if (!u && card) hideCard(card);
  document.dispatchEvent(new CustomEvent('updatestatus'));
}

// wentBack: this version was installed, did not start, and was taken away.
const wentBack = (self, version) => self.result.status === 'rolledback' && self.result.version === version;
// refused: the last update stopped at the signature. The installer does not
// look inside such a version, so it cannot say which one it was.
const refused = (self) => self.result.status === 'failed' && self.result.step === 'signature';
const REFUSED = () => t('The new version is not signed as it should be, so it was not installed. It may not come from who makes Ebi Furai: do not install it by hand.');

// checkForUpdate runs when the app opens and when it comes back to the
// foreground (at most once a minute, or every time while an update waits, so
// that the dot goes away as soon as the server is updated), and every 5
// minutes while it stays on screen.
export async function checkForUpdate({ force = false } = {}) {
  if (!state.me || !state.me.user.is_admin) return;
  if (!force && !state.update && Date.now() - lastCheck < RECHECK) return;
  lastCheck = Date.now();
  let r;
  try { r = await get('/api/admin/update'); } catch (e) { return; }
  state.selfUpdate = r.self || null;
  setUpdate(r.available ? r.update : null);
  if (!state.update || told(state.update.latest)) return;
  // Installed tonight by itself: nothing to do.
  if (r.self && r.self.auto && !wentBack(r.self, state.update.latest) && !refused(r.self)) return;
  showCard(state.update);
}

setInterval(() => { if (document.visibilityState === 'visible') checkForUpdate(); }, WHILE_OPEN);

function hideCard(el) {
  if (card === el) card = null;
  motion.toastOut(el).then(() => el.remove());
}

function showCard(u) {
  if (card) return;
  const el = h('div', { class: 'update-card', role: 'status' },
    tile('o-sparkles', 'aurora', 'sm'),
    h('div', { class: 'flex-1 min-w-0' },
      h('div', { class: 'font-semibold truncate', text: t('Ebi Furai {0}', u.latest) }),
      h('div', { class: 'text-[0.8125rem] text-muted truncate', text: t('New version available') })),
    h('button', { class: 'update-card-btn', type: 'button', text: t('What\'s new'), onclick: () => { setTold(u.latest); hideCard(el); openUpdate(u); } }),
    h('button', {
      class: 'icon-btn update-card-close', type: 'button', 'aria-label': t('Later'), title: t('Later'),
      onclick: () => { setTold(u.latest); hideCard(el); },
    }, icon('o-x-mark', 'w-5 h-5')));
  card = el;
  document.getElementById('toasts').prepend(el);
  motion.toastIn(el);
}

// ---- release notes ----

// A small, safe Markdown reader for the release notes: paragraphs, lists,
// **bold**, `code` and [links](https://…). Text only, never HTML.
function inline(text) {
  const out = [];
  const re = /\*\*([^*]+)\*\*|`([^`]+)`|\[([^\]]+)\]\((https:\/\/[^)\s]+)\)/g;
  let last = 0;
  let m;
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index));
    if (m[1]) out.push(h('strong', { text: m[1] }));
    else if (m[2]) out.push(h('code', { text: m[2] }));
    else out.push(h('a', { href: m[4], target: '_blank', rel: 'noopener noreferrer', text: m[3] }));
    last = re.lastIndex;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

export function renderNotes(md) {
  const box = h('div', { class: 'release-notes' });
  let list = null;
  let item = null;
  let para = null;
  for (const raw of (md || '').split('\n')) {
    const line = raw.trimEnd();
    const bullet = line.match(/^\s*[-*]\s+(.*)$/);
    if (bullet) {
      para = null;
      if (!list) { list = h('ul'); box.append(list); }
      item = h('li', {}, ...inline(bullet[1]));
      list.append(item);
    } else if (!line.trim()) {
      list = null; item = null; para = null;
    } else if (/^#{1,6}\s/.test(line)) {
      list = null; item = null; para = null;
      box.append(h('h4', { text: line.replace(/^#+\s*/, '') }));
    } else if (item && /^\s+/.test(line)) {
      item.append(' ', ...inline(line.trim())); // a list item that goes on
    } else if (para) {
      para.append(' ', ...inline(line.trim()));
    } else {
      list = null; item = null;
      para = h('p', {}, ...inline(line.trim()));
      box.append(para);
    }
  }
  return box;
}

function commandBox(label, cmd) {
  const copyBtn = h('button', { class: 'icon-btn', type: 'button', 'aria-label': t('Copy'), title: t('Copy') }, icon('o-document-duplicate', 'w-5 h-5'));
  copyBtn.addEventListener('click', () => {
    navigator.clipboard.writeText(cmd).then(() => toast(t('Copied')), () => toast(t('Copy failed'), 'error'));
  });
  return h('div', {},
    label ? h('div', { class: 'text-[0.8125rem] text-muted pb-1.5 px-1', text: label }) : null,
    h('div', { class: 'command-box' }, h('code', { text: cmd }), copyBtn));
}

// ---- updating from the app ----

// followUpdate covers the app until the server runs another version, or the
// installer says that it could not. before: when the last update ended.
function followUpdate(u, before) {
  const text = h('div', { class: 'text-muted text-[0.9375rem]', text: t('The server downloads the new version and restarts. It usually takes less than a minute.') });
  const title = h('div', { class: 'text-[1.125rem] font-semibold', text: t('Updating to {0}…', u.latest) });
  const spinner = h('div', { class: 'restore-spinner', 'aria-hidden': 'true' });
  const cardEl = h('div', { class: 'restore-card' }, spinner, title, text);
  const box = h('div', { class: 'restore-overlay update-overlay', role: 'status' }, cardEl);
  document.body.append(box);
  motion.swapIn([cardEl], 0);
  const stop = (heading, message) => {
    spinner.remove();
    title.textContent = heading;
    text.textContent = message;
    cardEl.append(h('button', { class: 'btn btn-primary w-full mt-4', type: 'button', text: t('Close'), onclick: () => { box.remove(); checkForUpdate({ force: true }); } }));
  };
  const started = Date.now();
  const poll = async () => {
    let r = null;
    try { r = await get('/api/admin/update'); } catch { /* restarting */ }
    const waited = Date.now() - started;
    if (r && r.self) {
      const { result, requested } = r.self;
      const ended = result.at !== before && result.status !== 'running';
      if (r.update.current === u.latest || (ended && result.status === 'ok')) { location.reload(); return; }
      if (ended && result.status === 'rolledback') { stop(t('Update not installed'), t('The new version did not start: the previous one is running again, with your data as it was.')); return; }
      if (ended && result.step === 'signature') { stop(t('Update not installed'), REFUSED()); return; }
      if (ended) {
        stop(t('Update not installed'), result.step === 'download'
          ? t('The new version could not be downloaded. Nothing has changed: try again later.')
          : t('Something went wrong before installing. Nothing has changed: the server\'s log tells why (journalctl -u ebi-furai-update).'));
        return;
      }
      if (requested && waited > 30000) { stop(t('Update not installed'), t('The updater on the server is not answering. Check it with: systemctl status ebi-furai-update.path')); return; }
    }
    if (waited > 120000) text.textContent = t('It is taking longer than usual. A large database can need several minutes: leave the server on.');
    setTimeout(poll, 2000);
  };
  setTimeout(poll, 1500);
}

function installControls(u, self) {
  const btn = h('button', { class: 'btn btn-primary w-full', type: 'button' }, icon('o-arrow-down-tray', 'w-5 h-5'), t('Update now'));
  btn.addEventListener('click', async () => {
    btn.disabled = true;
    try {
      await post('/api/admin/update/install');
      followUpdate(u, self.result.at);
    } catch (e) { showError(e); }
    btn.disabled = false;
  });
  return h('div', { class: 'flex flex-col gap-3' },
    wentBack(self, u.latest) ? h('p', { class: 'text-[0.9375rem] px-1 text-danger update-failed', text: t('This version was installed but did not start, so the previous one was put back. The server\'s log tells why (journalctl -u ebi-furai).') }) : null,
    refused(self) ? h('p', { class: 'text-[0.9375rem] px-1 text-danger update-failed', text: REFUSED() }) : null,
    btn,
    h('p', { class: 'text-[0.875rem] text-muted px-1', text: t('The app stops for a few seconds. If the new version does not start, the previous one comes back with your data.') }),
    h('p', { class: 'text-[0.875rem] text-muted px-1', text: self.auto
      ? t('Automatic updates are on: new versions are installed at night.')
      : t('To have new versions installed at night: Settings › Administration › Updates.') }));
}

// autoUpdateControls: the page Updates in Administration.
export function autoUpdateControls() {
  const sw = toggleSwitch(state.selfUpdate.auto);
  sw.addEventListener('change', async () => {
    try {
      state.selfUpdate.auto = (await put('/api/admin/update/auto', { enabled: sw.checked })).auto;
    } catch (e) { sw.setChecked(!sw.checked); showError(e); }
  });
  return h('div', { class: 'flex flex-col gap-3' },
    h('div', { class: 'group px-4' },
      h('div', { class: 'switch-row' }, h('span', { class: 'text-[1rem]', text: t('Update automatically') }), sw)),
    h('div', { class: 'text-[0.8125rem] text-muted px-1', text: t('New versions are installed between 3 and 5 at night, and the app stops for a few seconds. If a version does not start, the previous one comes back with your data and that version is not tried again.') }));
}

// updateDetails: what is new and how to update, for the window and for the
// page in Settings.
export function updateDetails(u) {
  const self = state.selfUpdate;
  const how = [];
  if (u.install === 'docker' || !u.install) how.push(commandBox(u.install ? '' : t('With Docker, in the folder of compose.yaml:'), COMMANDS.docker));
  if (u.install === 'service' || !u.install) how.push(commandBox(u.install ? '' : t('As a Linux service:'), COMMANDS.service));
  const published = u.published_at ? fullDate(Date.parse(u.published_at) / 1000) : '';
  return h('div', { class: 'flex flex-col gap-4' },
    h('div', { class: 'text-center pt-2' },
      tile('o-sparkles', 'aurora'),
      h('div', { class: 'text-[1.25rem] font-semibold pt-3', text: t('Ebi Furai {0}', u.latest) }),
      h('div', { class: 'text-[0.875rem] text-muted', text: published ? t('Released {0}. You have {1}.', published, u.current) : t('You have {0}.', u.current) })),
    h('div', { class: 'group px-4 py-3' }, renderNotes(u.notes)),
    ...(self ? [installControls(u, self)] : [
      h('div', { class: 'group-label', text: t('How to update') }),
      h('p', { class: 'text-[0.9375rem] text-muted px-1', text: u.install === 'docker'
        ? t('On the server, in the folder of compose.yaml:')
        : u.install === 'service' ? t('On the server:') : t('On the server, depending on how you installed it:') }),
      ...how,
      h('p', { class: 'text-[0.875rem] text-muted px-1', text: t('The app restarts in a few seconds, and devices get the new version the next time they open it.') }),
      u.install === 'service' ? h('p', { class: 'text-[0.875rem] text-muted px-1', text: t('Run it one last time: from then on, updates can be installed from here.') }) : null,
    ]),
    u.url ? h('a', { class: 'btn btn-plain w-full', href: u.url, target: '_blank', rel: 'noopener noreferrer' },
      icon('o-arrow-top-right-on-square', 'w-5 h-5'), t('Release on GitHub')) : null);
}

export function openUpdate(u) {
  const ref = {};
  const body = h('div', { class: 'px-4 pb-10' }, updateDetails(u));
  const header = h('div', { class: 'flex items-center px-2 h-14 sticky top-0 bg-bg z-10' },
    h('div', { class: 'w-20' }),
    h('div', { class: 'flex-1 text-center sheet-title', text: t('Update') }),
    h('button', { class: 'icon-btn on w-20 font-semibold text-[1.0625rem]', onclick: () => ref.sheet.close(), text: t('Done') }));
  ref.sheet = openSheet(h('div', { class: 'min-h-full' }, header, body), { full: true, wide: true });
}

// openFromNotification: the update notification opens the app at
// "#/update". The release may have been installed meanwhile.
export async function openFromNotification() {
  if (!state.me || !state.me.user.is_admin) return;
  let r;
  try { r = await get('/api/admin/update'); } catch (e) { return; }
  state.selfUpdate = r.self || null;
  if (r.available && r.update) {
    setUpdate(r.update);
    setTold(r.update.latest);
    if (card) hideCard(card);
    openUpdate(r.update);
  } else {
    setUpdate(null);
    toast(t('Ebi Furai is up to date'));
  }
}
