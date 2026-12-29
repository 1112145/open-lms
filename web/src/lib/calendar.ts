import type { Certificate, Meeting, MyCourseItem, MyPath } from './api.ts';
import { i18n } from './i18n.svelte.ts';
import { waitsForGrade } from './progress.ts';

export type Entry = { date: Date; name: string; href: string; kind: 'due' | 'overdue' | 'handed_in' | 'done' | 'expires' | 'live' };
type Mine = { courses: MyCourseItem[]; paths: MyPath[]; certificates: Certificate[]; meetings: Meeting[] };

/** Everything of a learner that has a date, with the earliest first. */
export function calendarEntries(mine: Mine, now: Date): Entry[] {
  const kind = (date: Date, completed: string | null, handedIn: boolean) =>
    completed ? 'done' : handedIn ? 'handed_in' : date < now ? 'overdue' : 'due';
  const out: Entry[] = [];
  for (const m of mine.meetings) {
    const date = new Date(m.starts_at);
    const time = date.toLocaleTimeString(i18n.locale, { hour: '2-digit', minute: '2-digit' });
    out.push({ date, name: time + ' · ' + m.title, href: '/learn/' + m.course_id, kind: 'live' });
  }
  for (const p of mine.paths) {
    if (!p.due_at) continue;
    const date = new Date(p.due_at);
    out.push({ date, name: p.name, href: '/', kind: kind(date, p.completed_at, waitsForGrade(p, mine.courses)) });
  }
  for (const c of mine.courses) {
    // The courses of a path usually have the same due date, which is listed once.
    if (!c.due_at || mine.paths.some((p) => p.due_at === c.due_at && p.course_ids.includes(c.id))) continue;
    const date = new Date(c.due_at);
    out.push({ date, name: c.title, href: `/learn/${c.id}`, kind: kind(date, c.completed_at, c.handed_in) });
  }
  // The list starts with the newest, which replaces earlier ones for the same course.
  const seen = new Set<number>();
  for (const c of mine.certificates) {
    if (c.expires_at && !seen.has(c.course_id)) {
      out.push({ date: new Date(c.expires_at), name: c.title, href: '/certificates', kind: 'expires' });
    }
    seen.add(c.course_id);
  }
  return out.sort((a, b) => a.date.getTime() - b.date.getTime());
}

/** The week from Monday to Sunday that a day is in. */
export function weekOf(day: Date): Date[] {
  const monday = day.getDate() - ((day.getDay() + 6) % 7);
  return Array.from({ length: 7 }, (_, i) => new Date(day.getFullYear(), day.getMonth(), monday + i));
}
