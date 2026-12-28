<script lang="ts">
  import { brand } from '#lib/brand.svelte.ts';
  import { i18n, t } from '#lib/i18n.svelte.ts';
  import { waitsForGrade } from '#lib/progress.ts';
  import Head from '../Head.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  type Entry = { date: Date; name: string; href: string; kind: 'due' | 'overdue' | 'handed_in' | 'done' | 'expires' | 'live' };

  const now = new Date();
  const kind = (date: Date, completed: string | null, handedIn: boolean) =>
    completed ? 'done' : handedIn ? 'handed_in' : date < now ? 'overdue' : 'due';

  let entries = $derived.by(() => {
    const out: Entry[] = [];
    for (const m of data.meetings) {
      const date = new Date(m.starts_at);
      const time = date.toLocaleTimeString(i18n.locale, { hour: '2-digit', minute: '2-digit' });
      out.push({ date, name: time + ' · ' + m.title, href: '/learn/' + m.course_id, kind: 'live' });
    }
    for (const p of data.paths) {
      if (!p.due_at) continue;
      const date = new Date(p.due_at);
      out.push({ date, name: p.name, href: '/', kind: kind(date, p.completed_at, waitsForGrade(p, data.courses)) });
    }
    for (const c of data.courses) {
      // The courses of a path usually have the same due date, which is listed once.
      if (!c.due_at || data.paths.some((p) => p.due_at === c.due_at && p.course_ids.includes(c.id))) continue;
      const date = new Date(c.due_at);
      out.push({ date, name: c.title, href: `/learn/${c.id}`, kind: kind(date, c.completed_at, c.handed_in) });
    }
    // The list starts with the newest, which replaces earlier ones for the same course.
    const seen = new Set<number>();
    for (const c of data.certificates) {
      if (c.expires_at && !seen.has(c.course_id)) {
        out.push({ date: new Date(c.expires_at), name: c.title, href: '/certificates', kind: 'expires' });
      }
      seen.add(c.course_id);
    }
    return out.sort((a, b) => a.date.getTime() - b.date.getTime());
  });

  /** The first day of the month on the screen. */
  let month = $state(new Date(now.getFullYear(), now.getMonth(), 1));
  const move = (by: number) => (month = new Date(month.getFullYear(), month.getMonth() + by, 1));

  // Whole weeks, from Monday to Sunday.
  let weeks = $derived.by(() => {
    const [year, m] = [month.getFullYear(), month.getMonth()];
    const last = new Date(year, m + 1, 0).getDate();
    const out: Date[][] = [];
    for (let monday = 1 - ((month.getDay() + 6) % 7); monday <= last; monday += 7) {
      out.push(Array.from({ length: 7 }, (_, i) => new Date(year, m, monday + i)));
    }
    return out;
  });
  const on = (day: Date) => entries.filter((e) => e.date.toDateString() === day.toDateString());
  let busy = $derived(weeks.flat().filter((day) => day.getMonth() === month.getMonth() && on(day).length));

  let locale = $derived(i18n.locale === 'vi' ? 'vi-VN' : 'en-GB');
  const weekday = (day: Date) => day.toLocaleDateString(locale, { weekday: 'short' });
  const colors = {
    live: 'bg-sky-50 text-sky-900',
    due: 'bg-brand-soft text-brand-dark',
    overdue: 'bg-red-50 text-red-800',
    handed_in: 'bg-stone-100 text-stone-600',
    done: 'bg-stone-100 text-stone-600',
    expires: 'bg-amber-50 text-amber-900',
  };
</script>

<svelte:head><title>{t('calendar')} · {brand.name}</title></svelte:head>

<Head />

<div class="mt-6 flex items-center gap-2">
  <h2 class="mr-auto text-lg font-semibold first-letter:uppercase" aria-live="polite">
    {month.toLocaleDateString(locale, { month: 'long', year: 'numeric' })}
  </h2>
  <button class="button-plain" onclick={() => (month = new Date(now.getFullYear(), now.getMonth(), 1))}>{t('today')}</button>
  <button class="button-plain" aria-label={t('previous_month')} onclick={() => move(-1)}>‹</button>
  <button class="button-plain" aria-label={t('next_month')} onclick={() => move(1)}>›</button>
</div>

<table class="mt-4 hidden w-full table-fixed border-collapse sm:table">
  <thead>
    <tr>
      {#each weeks[0] as day (day.getTime())}<th class="pb-2 text-sm font-medium text-stone-600">{weekday(day)}</th>{/each}
    </tr>
  </thead>
  <tbody>
    {#each weeks as week (week[0]!.getTime())}
      <tr>
        {#each week as day (day.getTime())}
          {const today = $derived(day.toDateString() === now.toDateString())}
          <td class="h-24 border border-stone-300 p-1.5 align-top {day.getMonth() === month.getMonth() ? 'bg-white' : 'text-stone-500'}">
            <span class="inline-flex size-6 items-center justify-center rounded-full text-sm {today ? 'bg-brand font-semibold text-white' : ''}">{day.getDate()}</span>
            {#each on(day) as entry (entry)}
              <a class="mt-1 block rounded px-1.5 py-1 text-sm {colors[entry.kind]}" href={entry.href}>
                <span class="block text-xs">{t(`calendar_${entry.kind}`)}</span>
                <span class="line-clamp-2 font-medium" title={entry.name}>{entry.name}</span>
              </a>
            {/each}
          </td>
        {/each}
      </tr>
    {/each}
  </tbody>
</table>

<!-- Seven columns do not fit on a phone. -->
<ol class="mt-4 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white sm:hidden">
  {#each busy as day (day.getTime())}
    <li class="flex gap-3 px-3 py-3">
      <div class="w-12 shrink-0 text-center">
        <span class="block text-xl font-semibold">{day.getDate()}</span>
        <span class="text-sm text-stone-600">{weekday(day)}</span>
      </div>
      <div class="min-w-0 grow space-y-2">
        {#each on(day) as entry (entry)}
          <a class="block rounded px-3 py-2 {colors[entry.kind]}" href={entry.href}>
            <span class="block text-sm">{t(`calendar_${entry.kind}`)}</span>
            <span class="font-medium">{entry.name}</span>
          </a>
        {/each}
      </div>
    </li>
  {:else}
    <li class="px-4 py-10 text-center text-stone-600">{t('calendar_empty')}</li>
  {/each}
</ol>
