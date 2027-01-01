// Data and backups (administrators): how long articles are kept, the size
// of the database, backups, copies on WebDAV, restore.

import { locale, t } from '../../i18n.js';
import { api, del, get, post, put } from '../../api.js';
import { actionSheet, confirmDialog, formDialog, h, icon, picker, showError, tile, toast } from '../../ui.js';
import * as offline from '../../offline/index.js';
import * as motion from '../../motion.js';

const sizeFmt = (n) => (n >= 1048576 ? `${(n / 1048576).toLocaleString(locale, { maximumFractionDigits: 1 })} MB` : `${Math.max(1, Math.round(n / 1024))} KB`);
const backupDay = new Intl.DateTimeFormat(locale, { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });

// A phrase nobody can guess: six groups of four, without the characters
// that look alike (0/o, 1/l/i).
function newPhrase() {
  const abc = 'abcdefghjkmnpqrstuvwxyz23456789';
  const out = [];
  while (out.length < 24) {
    for (const b of crypto.getRandomValues(new Uint8Array(32))) if (b < 248 && out.length < 24) out.push(abc[b % 31]);
  }
  return out.join('').match(/.{4}/g).join('-');
}

export function backupControls() {
  const info = h('div', { class: 'text-[0.8125rem] text-muted px-1' });
  const list = h('div', { class: 'group' });
  const make = h('button', { class: 'btn btn-plain w-full' }, icon('o-circle-stack', 'w-5 h-5'), t('Create a backup now'));
  const paint = (st) => {
    if (!st.enabled) {
      info.textContent = t('Automatic backups are off (BACKUPS=false in the .env file).');
      list.replaceChildren();
      make.hidden = true;
      davBox.hidden = true;
      return;
    }
    info.textContent = t('A compressed copy of the database every day. The last {0} days and {1} weeks are kept, in the {2} folder of the server. It contains accounts and feed passwords: keep it somewhere safe.', st.keep_daily, st.keep_weekly, st.dir);
    if (!st.items.length) {
      list.replaceChildren(h('div', { class: 'px-4 py-3 text-muted text-[0.9375rem]', text: t('No backup yet: the first one is made a few minutes after start.') }));
      return;
    }
    list.replaceChildren(...st.items.map((b) => {
      const when = backupDay.format(new Date(b.time));
      return h('div', { class: 'flex items-center gap-3 px-3 py-2.5' },
        tile('o-circle-stack', 'indigo', 'sm'),
        h('span', { class: 'flex-1 min-w-0' },
          h('span', { class: 'block text-[1rem] truncate', text: when }),
          h('span', { class: 'block text-[0.8125rem] text-muted', text: sizeFmt(b.size) })),
        h('button', { class: 'icon-btn', 'aria-label': t('Restore the backup of {0}', when), onclick: () => restoreBackup({ name: b.name, when }) },
          icon('o-arrow-uturn-left', 'w-5 h-5')),
        h('a', { class: 'icon-btn', href: '/api/admin/backups/' + encodeURIComponent(b.name), download: b.name, 'aria-label': t('Download') },
          icon('o-arrow-down-tray', 'w-5 h-5')),
        h('button', { class: 'icon-btn', 'aria-label': t('Delete the backup of {0}', when), onclick: () => deleteBackup(b, when, st) },
          icon('o-trash', 'w-5 h-5')));
    }));
    paintDav(st.webdav || {});
  };
  // Deleting removes the file from this server only.
  const deleteBackup = async (b, when, st) => {
    const ok = await confirmDialog({
      title: t('Delete the backup of {0}?', when),
      message: st.webdav && st.webdav.configured
        ? t('It is removed from this server. Its copy on the WebDAV folder stays until the rotation removes it there.')
        : t('It is removed from this server and cannot be recovered.'),
      okLabel: t('Delete'), destructive: true, icon: 'o-trash',
    });
    if (!ok) return;
    try {
      await del(`/api/admin/backups/${encodeURIComponent(b.name)}`);
      toast(t('Backup deleted'));
      load();
    } catch (e) { showError(e); }
  };

  // ---- copies on a WebDAV server ----
  const dav = h('div', { class: 'group' });
  const davNote = h('div', { class: 'text-[0.8125rem] text-muted px-1' });
  let davTimer = 0;
  const paintDav = (w) => {
    clearTimeout(davTimer);
    davNote.textContent = w.encrypted
      ? t('Every backup is also copied, encrypted, to a folder of a WebDAV server, where the same days and weeks are kept.')
      : t('Every backup is also copied to a folder of a WebDAV server (Nextcloud, a NAS, Koofr…), where the same days and weeks are kept. The copies hold every account: use a server you trust.');
    if (!w.configured) {
      dav.replaceChildren(h('button', { class: 'row-btn px-3 py-2.5 w-full text-left', onclick: () => editDav(w) },
        tile('o-cloud-arrow-up', 'sky', 'sm'),
        h('span', { class: 'flex-1 text-[1rem]', text: t('Copy to a WebDAV server…') }),
        icon('o-chevron-right', 'w-5 h-5 text-faint')));
      return;
    }
    const s = w.status || {};
    let line;
    let tone = 'mint';
    if (s.syncing) line = t('Copying now…');
    else if (s.last_error) { line = t('Last attempt failed: {0}', s.last_error); tone = 'rose'; }
    else if (s.last_ok) line = t('Up to date, {0} copies there. Last check {1}.', s.count, backupDay.format(new Date(s.last_ok)));
    else line = t('Waiting for the first copy.');
    dav.replaceChildren(
      h('button', { class: 'row-btn px-3 py-2.5 w-full text-left', onclick: () => editDav(w) },
        tile('o-cloud-arrow-up', tone, 'sm'),
        h('span', { class: 'flex-1 min-w-0' },
          h('span', { class: 'block text-[1rem] truncate', text: w.url }),
          h('span', { class: 'block text-[0.8125rem] ' + (s.last_error ? 'text-danger' : 'text-muted'), text: line })),
        icon('o-chevron-right', 'w-5 h-5 text-faint')),
      h('button', {
        class: 'row-btn px-3 py-2.5 w-full text-left', disabled: !!s.syncing,
        onclick: async () => {
          try { paintDav(await post('/api/admin/backups/webdav/sync')); setTimeout(load, 1500); } catch (e) { showError(e); }
        },
      }, tile('o-arrow-path', 'indigo', 'sm'), h('span', { class: 'flex-1 text-[1rem]', text: t('Copy now') })),
      cryptRow(w));
    // While copying, look again in a moment.
    if (s.syncing) davTimer = setTimeout(load, 2500);
  };
  // ---- encrypted copies ----
  const cryptRow = (w) => h('button', { class: 'row-btn px-3 py-2.5 w-full text-left', onclick: () => (w.encrypted ? cryptMenu(w) : encryptDav(w)) },
    tile('o-lock-closed', w.encrypted ? 'mint' : 'sunset', 'sm'),
    h('span', { class: 'flex-1 min-w-0' },
      h('span', { class: 'block text-[1rem]', text: w.encrypted ? t('Encrypted copies') : t('Encrypt the copies…') }),
      h('span', { class: 'block text-[0.8125rem] text-muted', text: w.encrypted
        ? t('Only your secret phrase opens them.')
        : t('Now whoever opens that folder can read them.') })),
    icon('o-chevron-right', 'w-5 h-5 text-faint'));
  const encryptDav = async (w) => {
    const values = await formDialog({
      title: w.encrypted ? t('Change the phrase') : t('Encrypt the copies'),
      message: t('Keep this phrase outside the server, for example in your password manager. Without it nobody can open the copies, not even you.'),
      fields: [
        { name: 'phrase', label: t('Secret phrase'), value: newPhrase(), copy: true, autofocus: false },
        { name: 'saved', type: 'switch', label: t('I have saved the phrase') },
        { name: 'current', type: 'password', label: t('Confirm with your password'), autocomplete: 'current-password' },
      ],
      okLabel: w.encrypted ? t('Change') : t('Encrypt'),
      validate: async (v) => {
        if (v.phrase.trim().length < 12) return t('The phrase needs at least 12 characters');
        if (!v.saved) return t('Save the phrase first, then turn on the switch');
        if (!v.current) return t('Enter the password');
        await put('/api/admin/backups/webdav/encryption', { phrase: v.phrase.trim(), current: v.current });
        return null;
      },
    });
    if (!values) return;
    toast(t('The copies are being encrypted'));
    load();
  };
  // The phrase again, after the password.
  const showPhrase = async () => {
    let phrase = '';
    const ok = await formDialog({
      title: t('Show the phrase'),
      fields: [{ name: 'current', type: 'password', label: t('Confirm with your password'), autocomplete: 'current-password' }],
      okLabel: t('Show'),
      validate: async (v) => {
        if (!v.current) return t('Enter the password');
        ({ phrase } = await post('/api/admin/backups/webdav/encryption/phrase', { current: v.current }));
        return null;
      },
    });
    if (!ok) return;
    await formDialog({
      title: t('Secret phrase'),
      message: t('Keep it outside the server: without it the copies cannot be opened.'),
      fields: [{ name: 'phrase', value: phrase, copy: true, readonly: true, autofocus: false }],
      okLabel: t('Done'),
    });
  };
  const stopCrypt = async () => {
    const ok = await formDialog({
      title: t('Stop encrypting the copies?'),
      message: t('New copies will be readable by whoever opens the folder. Those already there stay encrypted until the rotation removes them: keep the phrase until then.'),
      fields: [{ name: 'current', type: 'password', label: t('Confirm with your password'), autocomplete: 'current-password' }],
      okLabel: t('Stop'), destructive: true,
      validate: async (v) => {
        if (!v.current) return t('Enter the password');
        await post('/api/admin/backups/webdav/encryption/stop', { current: v.current });
        return null;
      },
    });
    if (ok) load();
  };
  const cryptMenu = (w) => actionSheet({
    title: t('Encrypted copies'),
    message: t('The copies on WebDAV open only with the secret phrase. The backups on this server are not encrypted.'),
    actions: [
      { label: t('Show the phrase'), icon: 'o-key', onSelect: showPhrase },
      { label: t('Change the phrase'), icon: 'o-arrow-path', onSelect: () => encryptDav(w) },
      { label: t('Stop encrypting'), icon: 'o-no-symbol', destructive: true, onSelect: stopCrypt },
    ],
  });
  const editDav = async (w) => {
    const fields = [
      { name: 'url', label: t('Folder address'), value: w.url || '', placeholder: 'https://cloud.example.org/remote.php/dav/files/me/Backup/', inputmode: 'url' },
      { name: 'user', label: t('Username'), value: w.user || '', autocomplete: 'off' },
      { name: 'password', type: 'password', label: t('Password'), placeholder: w.has_password ? t('Unchanged') : '', autocomplete: 'new-password' },
      { name: 'current', type: 'password', label: t('Confirm with your password'), autocomplete: 'current-password' },
    ];
    const values = await formDialog({
      title: t('Copies on WebDAV'),
      message: t('The address of the folder: it is created if it does not exist. For Nextcloud and ownCloud, an app password is better than the account password.'),
      fields, okLabel: t('Save'),
      validate: async (v) => {
        if (!v.url) return t('Enter the address of the folder');
        if (!v.current) return t('Enter the password');
        try { await put('/api/admin/backups/webdav', { url: v.url, user: v.user, password: v.password, current: v.current }); } catch (e) { return e.message; }
        return null;
      },
    });
    if (!values) return;
    toast(t('Saved: the backups are being copied'));
    load();
  };
  const stopDav = h('button', { class: 'btn btn-plain w-full', onclick: async () => {
    const ok = await confirmDialog({
      title: t('Stop the copies on WebDAV?'), message: t('The copies already there stay on the server.'),
      okLabel: t('Stop'), destructive: true, icon: 'o-cloud-arrow-up',
    });
    if (!ok) return;
    try { await del('/api/admin/backups/webdav'); load(); } catch (e) { showError(e); }
  } }, t('Stop the copies on WebDAV'));
  const davBox = h('div', { class: 'flex flex-col gap-3' }, h('div', { class: 'group-label', text: t('Copies elsewhere') }), davNote, dav, stopDav);
  const paintStop = (st) => { stopDav.hidden = !(st.webdav && st.webdav.configured); };
  const load = async () => {
    try { const st = await get('/api/admin/backups'); paint(st); paintStop(st); } catch (e) { info.textContent = ''; showError(e); }
  };
  make.addEventListener('click', async () => {
    make.disabled = true;
    try {
      await post('/api/admin/backups');
      await load();
      if (list.firstElementChild) motion.swapIn([list.firstElementChild], 1);
      toast(t('Backup created'));
    } catch (e) { showError(e); }
    make.disabled = false;
  });
  // Restore from a file saved elsewhere (or from another installation).
  const fileInput = h('input', { type: 'file', accept: '.gz,.db,.age,application/gzip,application/x-sqlite3', class: 'hidden' });
  fileInput.addEventListener('change', () => {
    const file = fileInput.files && fileInput.files[0];
    fileInput.value = '';
    if (file) restoreBackup({ file });
  });
  const fromFile = h('button', { class: 'btn btn-plain w-full', onclick: () => fileInput.click() },
    icon('o-arrow-up-tray', 'w-5 h-5'), t('Restore from a file…'));
  load();
  return h('div', { class: 'flex flex-col gap-3' }, storageControls(),
    h('div', { class: 'group-label', text: t('Backups') }), info, list, make, fromFile, fileInput, davBox);
}

const RETENTION = [30, 60, 90, 180, 365, 0];
const daysLabel = (d) => (d === 0 ? t('Forever') : d === 365 ? t('1 year') : t('{0} days', d));
const countFmt = (n) => n.toLocaleString(locale);

// How long articles are kept (for every user) and how much the database
// takes. Starred articles and those saved for later stay whatever their age.
function storageControls() {
  const box = h('div', { class: 'flex flex-col gap-3' });
  const paint = (st) => {
    const options = [...new Set([...RETENTION, st.retention_days])]
      .sort((a, b) => (a || Infinity) - (b || Infinity))
      .map((d) => ({ value: d, label: daysLabel(d) }));
    const keep = picker({ title: t('Keep articles for'), value: st.retention_days, options });
    keep.classList.add('retention-pick');
    keep.setAttribute('aria-label', `${t('Keep articles for')}: ${daysLabel(st.retention_days)}`);
    keep.addEventListener('change', () => change(st, Number(keep.value), keep));
    box.replaceChildren(
      h('div', { class: 'group-label', text: t('Articles') }),
      h('div', { class: 'group px-4' },
        h('div', { class: 'switch-row' },
          h('div', { class: 'min-w-0' },
            h('div', { class: 'text-[1rem]', text: t('Keep articles for') }),
            h('div', { class: 'text-[0.75rem] text-muted', text: t('For every user. Starred articles and those saved for later are never deleted.') })),
          keep),
        h('div', { class: 'switch-row storage-row' },
          h('div', { class: 'min-w-0' },
            h('div', { class: 'text-[1rem]', text: t('Database') }),
            h('div', { class: 'text-[0.75rem] text-muted', text: t('{0} articles, {1} kept forever', countFmt(st.articles), countFmt(st.kept)) })),
          h('span', { class: 'storage-size tabular-nums', text: sizeFmt(st.db_bytes) }))),
      h('div', { class: 'text-[0.8125rem] text-muted px-1', text: t('The space freed by deleted articles is used again for new ones: the file does not get smaller.') }));
  };
  // A shorter time deletes the older articles now: ask first.
  const change = async (st, days, keep) => {
    const shorter = days !== 0 && (st.retention_days === 0 || days < st.retention_days);
    if (shorter) {
      const ok = await confirmDialog({
        title: t('Delete the articles older than {0}?', daysLabel(days).toLowerCase()),
        message: t('They are deleted now, for every user, and cannot be recovered. Starred articles and those saved for later stay.'),
        okLabel: t('Delete'), destructive: true, icon: 'o-trash',
      });
      if (!ok) { paint(st); return; }
    }
    keep.disabled = true;
    try {
      const next = await put('/api/admin/storage', { retention_days: days });
      paint(next);
      toast(next.deleted ? t('{0} old articles deleted', countFmt(next.deleted)) : t('Saved'));
    } catch (e) { showError(e); paint(st); }
  };
  get('/api/admin/storage').then(paint).catch(showError);
  return box;
}

// Restoring replaces every account, feed and article with the backup's.
// The server saves the current state first, then restarts: here we wait
// for it and reload, and everyone signs in again.
export async function restoreBackup({ name, when, file }) {
  const sealed = !!file && (await file.slice(0, 18).text()) === 'age-encryption.org';
  const values = await formDialog({
    title: t('Restore the backup?'),
    message: (file ? t('The database will be replaced with the file "{0}".', file.name) : t('The database will be replaced with the backup of {0}.', when))
      + ' ' + t('A copy of how things are now is saved first, so you can go back. Every device, this one too, will have to sign in again.'),
    fields: [
      ...(sealed ? [{ name: 'phrase', label: t('Secret phrase of the copies') }] : []),
      { name: 'password', type: 'password', label: t('Confirm with your password'), autocomplete: 'current-password' },
    ],
    okLabel: t('Restore'),
    destructive: true,
    validate: async (v) => {
      if (sealed && !v.phrase.trim()) return t('Enter the secret phrase');
      if (!v.password) return t('Enter the password');
      if (file) {
        const fd = new FormData();
        fd.append('password', v.password); // first: a wrong one stops the upload early
        if (sealed) fd.append('phrase', v.phrase.trim());
        fd.append('file', file);
        await api('POST', '/api/admin/backups/restore', fd);
      } else {
        await post(`/api/admin/backups/${encodeURIComponent(name)}/restore`, { password: v.password });
      }
      return null;
    },
  });
  if (values) waitForRestart();
}

function waitForRestart() {
  const box = h('div', { class: 'restore-overlay', role: 'status' },
    h('div', { class: 'restore-card' },
      h('div', { class: 'restore-spinner', 'aria-hidden': 'true' }),
      h('div', { class: 'text-[1.125rem] font-semibold', text: t('Restoring…') }),
      h('div', { class: 'text-muted text-[0.9375rem]', text: t('The server is restarting with the backup. It takes a few seconds.') })));
  document.body.append(box);
  motion.swapIn([box.firstElementChild], 0);
  const started = Date.now();
  const poll = async () => {
    // The old server answers until it stops: wait a moment before asking.
    if (Date.now() - started > 2000) {
      try {
        const r = await fetch('/healthz', { cache: 'no-store' });
        if (r.ok) {
          try { await offline.wipe(); } catch { /* nothing saved */ }
          location.reload();
          return;
        }
      } catch { /* still restarting */ }
    }
    if (Date.now() - started > 120000) {
      box.querySelector('.text-muted').textContent = t('The server is taking long: check its log, then reload the page.');
      return;
    }
    setTimeout(poll, 1000);
  };
  poll();
}
