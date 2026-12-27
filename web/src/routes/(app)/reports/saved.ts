import type { Person } from '#lib/api.ts';
import { formatDate, i18n, t } from '#lib/i18n.svelte.ts';

export type SavedReport = {
  id: number;
  name: string;
  content: 'progress' | 'certificates';
  courses: { type: 'all' | 'course' | 'path'; id: number; name: string };
  people: { type: 'all' | 'group' | 'team'; id: number; name: string };
  status: '' | 'completed' | 'open' | 'overdue' | 'valid' | 'expiring' | 'expired';
  days: number | null;
  format: 'xlsx' | 'csv';
  every: (typeof schedules)[number];
  on_day: number;
  next_on: string | null;
  recipients: Person[];
  owner: { id: number; name: string };
  stopped: boolean;
};

export const schedules = ['never', 'day', 'week', 'month'] as const;
/** What a report can show. */
export const progress = ['progress_all', 'progress_completed', 'progress_open', 'progress_overdue'] as const;
export const certificates = ['certificates_all', 'certificates_valid', 'certificates_expiring', 'certificates_expired'] as const;
export type Subject = (typeof progress)[number] | (typeof certificates)[number];

export const subject = (r: SavedReport) => `${r.content}_${r.status || 'all'}` as Subject;

/** The name of a day, from 1 for Monday to 7. */
export const weekday = (day: number) =>
  new Date(Date.UTC(2024, 0, day)).toLocaleDateString(i18n.locale === 'vi' ? 'vi-VN' : 'en-GB', { weekday: 'long', timeZone: 'UTC' });

export function describeContent(r: SavedReport): string {
  const what =
    r.days === null ? t(`report_${subject(r)}`) : t(r.content === 'progress' ? 'report_last_days' : 'report_next_days', { count: r.days });
  return [
    what,
    ...(r.courses.type === 'all' ? [] : [`${t(`choose_${r.courses.type}`)}: ${r.courses.name}`]),
    ...(r.people.type === 'group' ? [`${t('choose_group')}: ${r.people.name}`] : r.people.type === 'team' ? [t('report_team', r.people)] : []),
  ].join(' · ');
}

export function describeSchedule(r: SavedReport): string {
  const when = t(`report_sent_${r.every}`, { day: r.every === 'week' ? weekday(r.on_day) : r.on_day });
  // Without a time the date would be taken as UTC.
  return r.next_on && !r.stopped ? `${when}, ${t('report_next', { date: formatDate(`${r.next_on}T00:00`) })}` : when;
}

export function describeRecipients({ recipients }: SavedReport): string {
  const names = recipients.slice(0, 3).map((p) => p.name).join(', ');
  const count = recipients.length - 3;
  return count > 0 ? t('report_to_more', { names, count }) : t('report_to', { names });
}
