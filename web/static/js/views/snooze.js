// "Remind me later": an article put off until a time leaves the lists and
// the counts (it is read meanwhile, in Reeder too) and waits in the Snoozed
// collection; then it comes back unread at the top, with a notification.
// The times are the device's own: this evening, tomorrow morning, Saturday
// morning, next Monday, or a date and time chosen in a form.

import { t, locale } from '../i18n.js';
import { actionSheet, formDialog } from '../ui.js';

const EVENING = 19, MORNING = 8, WEEKEND = 9;

function at(base, addDays, hour) {
  const d = new Date(base);
  d.setDate(d.getDate() + addDays);
  d.setHours(hour, 0, 0, 0);
  return d;
}

// choices(now): the quick choices that make sense at this moment.
export function choices(now = new Date()) {
  const out = [];
  if (now.getHours() < EVENING - 1) out.push({ label: t('This evening'), icon: 'o-moon', tone: 'indigo', when: at(now, 0, EVENING) });
  out.push({ label: t('Tomorrow morning'), icon: 'o-sun', tone: 'sunset', when: at(now, 1, MORNING) });
  // Saturday, unless tomorrow is Saturday (already there) or it is the weekend.
  const day = now.getDay(); // 0 Sunday … 6 Saturday
  if (day >= 1 && day <= 4) out.push({ label: t('Saturday morning'), icon: 'o-calendar-days', tone: 'mint', when: at(now, 6 - day, WEEKEND) });
  const toMonday = ((8 - day) % 7) || 7;
  out.push({ label: t('Next Monday'), icon: 'o-calendar-days', tone: 'sky', when: at(now, toMonday, MORNING) });
  return out;
}

const timeFmt = new Intl.DateTimeFormat(locale, { hour: 'numeric', minute: '2-digit' });
const dayFmt = new Intl.DateTimeFormat(locale, { weekday: 'long' });
const dateFmt = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'long' });

// whenLabel(ts): "this evening at 19:00", "tomorrow at 8:00", "Saturday at
// 9:00", "24 December at 10:00".
export function whenLabel(ts) {
  const d = new Date(ts * 1000);
  const now = new Date();
  const days = Math.round((new Date(d.getFullYear(), d.getMonth(), d.getDate()) - new Date(now.getFullYear(), now.getMonth(), now.getDate())) / 86400000);
  const time = timeFmt.format(d);
  if (days <= 0) return d.getHours() >= 17 ? t('this evening at {0}', time) : t('today at {0}', time);
  if (days === 1) return t('tomorrow at {0}', time);
  if (days < 7) return t('{0} at {1}', dayFmt.format(d), time);
  return t('{0} at {1}', dateFmt.format(d), time);
}

const pad = (n) => String(n).padStart(2, '0');
const localValue = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;

// ask(title): the choices in a menu; resolves the time chosen (unix
// seconds) or 0.
export async function ask(title) {
  const chosen = await actionSheet({
    title: t('Remind me later'),
    message: title,
    actions: [
      ...choices().map((c) => ({
        label: `${c.label} · ${timeFmt.format(c.when)}`, icon: c.icon, tone: c.tone, until: Math.floor(c.when / 1000),
      })),
      { label: t('Choose a date and time…'), icon: 'o-clock', tone: 'plain', until: -1 },
    ],
  });
  if (!chosen) return 0;
  if (chosen.until !== -1) return chosen.until;
  const start = at(new Date(), 1, MORNING);
  const r = await formDialog({
    title: t('Remind me later'),
    fields: [{ name: 'when', type: 'datetime-local', label: t('Date and time'), value: localValue(start) }],
    okLabel: t('Snooze'),
    validate: ({ when }) => {
      const d = new Date(when);
      if (!when || isNaN(d)) return t('Choose a date and time');
      if (d <= new Date()) return t('Choose a time in the future');
      if (d - new Date() > 365 * 86400000) return t('Choose a time within a year');
      return '';
    },
  });
  return r ? Math.floor(new Date(r.when) / 1000) : 0;
}
