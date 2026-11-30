// Reading: how often feeds are refreshed, duplicates and the like.

import { t } from '../../i18n.js';
import { put } from '../../api.js';
import { getPrefs, setPref } from '../../prefs.js';
import { state } from '../../state.js';
import { h, icon, picker, showError, toast, toggleSwitch } from '../../ui.js';
import * as listen from '../listen.js';

// "5 minutes", "1 hour", "6 hours", "1 day"
function intervalLabel(m) {
  if (m < 60) return t('{0} minutes', m);
  if (m < 1440) return m === 60 ? t('1 hour') : t('{0} hours', m / 60);
  return m === 1440 ? t('1 day') : t('{0} days', m / 1440);
}

// How often the server refreshes this user's feeds (stored on the server).
export function refreshControl() {
  const def = state.me.default_refresh_minutes || 20;
  const choices = [0, 5, 10, 15, 20, 30, 60, 120, 360, 720, 1440];
  const sel = picker({
    title: t('Refresh feeds every'),
    value: state.me.user.refresh_minutes || 0,
    options: choices.map((m) => ({ value: m, label: m === 0 ? t('{0} (default)', intervalLabel(def)) : intervalLabel(m) })),
  });
  sel.addEventListener('change', async () => {
    const minutes = Number(sel.value);
    try {
      await put('/api/me/refresh', { minutes });
      state.me.user.refresh_minutes = minutes;
      toast(t('Feeds refresh every {0}', intervalLabel(minutes || def)));
    } catch (e) { showError(e); }
  });
  return h('div', { class: 'flex flex-col gap-1.5' },
    h('span', { class: 'field-label', text: t('Refresh feeds every') }), sel,
    h('span', { class: 'text-[0.75rem] text-muted px-1', text: t('It applies to all your feeds. Pulling down the list refreshes them now.') }));
}

export function readingControls() {
  const thumbs = toggleSwitch(getPrefs().thumbs !== false);
  thumbs.addEventListener('change', () => setPref('thumbs', thumbs.checked));
  const sw = toggleSwitch(getPrefs().mark_on_scroll === true);
  sw.addEventListener('change', () => setPref('mark_on_scroll', sw.checked));
  // Account-wide (the server applies it when articles arrive).
  const dups = toggleSwitch(state.me.user.dedup !== false);
  dups.addEventListener('change', async () => {
    try {
      await put('/api/me/dedup', { on: dups.checked });
      state.me.user.dedup = dups.checked;
      toast(dups.checked ? t('Duplicates of new articles are merged') : t('Duplicates are no longer merged'));
    } catch (e) { dups.setChecked(!dups.checked); showError(e); }
  });
  return h('div', { class: 'flex flex-col gap-3' }, refreshControl(), h('div', { class: 'group px-4' },
    h('div', { class: 'switch-row' },
      h('div', {}, h('div', { class: 'text-[1rem]', text: t('Images in the list') }),
        h('div', { class: 'text-[0.8125rem] text-muted', text: t('Show the preview on the right of each article') })),
      thumbs),
    h('div', { class: 'switch-row' },
      h('div', {}, h('div', { class: 'text-[1rem]', text: t('Mark as read while scrolling') }),
        h('div', { class: 'text-[0.8125rem] text-muted', text: t('Articles leaving the screen upwards become read') })),
      sw),
    h('div', { class: 'switch-row' },
      h('div', {}, h('div', { class: 'text-[1rem]', text: t('Merge duplicates') }),
        h('div', { class: 'text-[0.8125rem] text-muted', text: t('The same article from two feeds (a newspaper and Google News) shows up only once and is marked read everywhere. It applies to all devices.') })),
      dups)));
}

// Listen: the voice for each language the device can speak, the speed and
// continuous listening. They belong to the device (iPhone and iPad have
// different voices). The list is drawn again when the voices change (they
// arrive late, or one has just been downloaded).
const LANG_NAMES = { it: 'Italian', en: 'English', fr: 'French', de: 'German', es: 'Spanish' };

function voiceLabel(v) {
  const q = listen.voiceQuality(v);
  const region = v.lang.replace('_', '-').split('-')[1];
  const extra = [region, q === 'premium' ? t('Premium') : q === 'enhanced' ? t('Enhanced') : ''].filter(Boolean).join(', ');
  return extra ? `${v.name} (${extra})` : v.name;
}

function voiceRows() {
  const ui = (document.documentElement.lang || 'it').slice(0, 2);
  const langs = listen.LANGS.slice().sort((a, b) => (b === ui) - (a === ui));
  const rows = [];
  for (const lang of langs) {
    const voices = listen.voicesFor(lang);
    if (!voices.length) continue;
    const best = listen.pickVoice(lang, { chosen: false });
    const chosen = (getPrefs().listen_voices || {})[lang] || '';
    const options = [{ value: '', label: t('Automatic: {0}', best ? best.name : '') }];
    voices.slice().sort((a, b) => (listen.oddVoice(a) - listen.oddVoice(b)) || a.name.localeCompare(b.name))
      .forEach((v) => options.push({ value: v.voiceURI, label: voiceLabel(v) }));
    const sel = picker({ title: t(LANG_NAMES[lang]), value: voices.some((v) => v.voiceURI === chosen) ? chosen : '', options });
    sel.classList.add('flex-1', 'min-w-0');
    sel.addEventListener('change', () => {
      setPref('listen_voices', { ...(getPrefs().listen_voices || {}), [lang]: sel.value || undefined });
      listen.tryVoice(lang, listen.pickVoice(lang));
    });
    const tryBtn = h('button', {
      type: 'button', class: 'btn btn-plain listen-try', 'aria-label': t('Try the voice: {0}', t(LANG_NAMES[lang]).toLowerCase()),
      onclick: () => listen.tryVoice(lang, listen.pickVoice(lang)),
    }, icon('s-play', 'w-4 h-4 text-accent'), h('span', { text: t('Try') }));
    rows.push(h('div', { class: 'flex flex-col gap-1.5' },
      h('span', { class: 'field-label', text: t(LANG_NAMES[lang]) }),
      h('div', { class: 'flex items-center gap-2' }, sel, tryBtn)));
  }
  return rows;
}

export function listenControls() {
  if (!listen.supported()) return h('div', { class: 'text-[0.8125rem] text-muted px-1', text: t('This browser cannot read articles aloud.') });
  const voicesBox = h('div', { class: 'flex flex-col gap-3' });
  const fill = () => {
    const rows = voiceRows();
    voicesBox.replaceChildren(...(rows.length ? rows
      : [h('div', { class: 'text-[0.8125rem] text-muted px-1', text: t('The browser has not given the list of voices yet. Articles are still read with the system voice for their language.') })]));
  };
  fill();
  const off = listen.onVoicesChange(() => { if (!voicesBox.isConnected) { off(); return; } fill(); });

  const speed = picker({
    title: t('Speed'), value: listen.rate(),
    options: listen.RATES.map((r) => ({ value: r, label: listen.rateLabel(r) })),
  });
  speed.addEventListener('change', () => setPref('listen_rate', Number(speed.value)));

  const cont = toggleSwitch(listen.continuous());
  cont.addEventListener('change', () => setPref('listen_continue', cont.checked));

  return h('div', { class: 'flex flex-col gap-3' },
    voicesBox,
    h('div', { class: 'text-[0.75rem] text-muted px-1', text: t('On the iPhone and iPad Safari only offers some of the voices: those downloaded in Settings › Accessibility › Spoken Content › Voices usually do not show up here (a limit of Safari).') }),
    h('div', { class: 'flex flex-col gap-1.5' }, h('span', { class: 'field-label', text: t('Speed') }), speed),
    h('div', { class: 'group px-4' },
      h('div', { class: 'switch-row' },
        h('div', {}, h('div', { class: 'text-[1rem]', text: t('Continuous listening') }),
          h('div', { class: 'text-[0.8125rem] text-muted', text: t('At the end of an article the next one of the list starts. The articles you listen to become read.') })),
        cont)));
}
