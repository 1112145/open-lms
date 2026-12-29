<script lang="ts">
  import { brand } from '#lib/brand.svelte.ts';
  import { calendarEntries } from '#lib/calendar.ts';
  import { i18n, t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import Head from '../Head.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  const now = new Date();
  let entries = $derived(calendarEntries(data, now));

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
    live: 'bg-pine-50 text-pine-700',
    due: 'bg-amber-200 text-amber-900',
    overdue: 'bg-red-50 text-red-800',
    handed_in: 'bg-stone-100 text-stone-700',
    done: 'bg-stone-100 text-stone-700',
    expires: 'bg-amber-50 text-amber-800',
  };
</script>

<svelte:head><title>{t('calendar')} · {brand.name}</title></svelte:head>

<Head news={data.announcements} />

<div class="mt-6 flex items-center gap-2">
  <h2 class="mr-auto text-xl font-bold first-letter:uppercase" aria-live="polite">
    {month.toLocaleDateString(locale, { month: 'long', year: 'numeric' })}
  </h2>
  <button class="button-plain shrink-0" onclick={() => (month = new Date(now.getFullYear(), now.getMonth(), 1))}>{t('today')}</button>
  <button class="button-plain px-3.5" aria-label={t('previous_month')} onclick={() => move(-1)}><Icon name="previous" /></button>
  <button class="button-plain px-3.5" aria-label={t('next_month')} onclick={() => move(1)}><Icon name="next" /></button>
</div>

<div class="card mt-4 hidden overflow-hidden px-4 pt-4 pb-2 sm:block">
<table class="w-full table-fixed border-collapse">
  <thead>
    <tr>
      {#each weeks[0] as day (day.getTime())}<th class="pb-2 text-sm font-semibold text-stone-600">{weekday(day)}</th>{/each}
    </tr>
  </thead>
  <tbody>
    {#each weeks as week (week[0]!.getTime())}
      <tr>
        {#each week as day (day.getTime())}
          {const today = $derived(day.toDateString() === now.toDateString())}
          <td class="h-26 border-t border-stone-200 p-1.5 align-top {day.getMonth() === month.getMonth() ? '' : 'text-stone-500'}">
            <span class="inline-flex size-7 items-center justify-center rounded-lg text-sm {today ? 'bg-pine-600 font-bold text-white' : 'font-medium'}">{day.getDate()}</span>
            {#each on(day) as entry (entry)}
              <a class="mt-1 block rounded-lg px-2 py-1 text-sm {colors[entry.kind]}" href={entry.href}>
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
</div>

<!-- Seven columns do not fit on a phone. -->
<ol class="card mt-4 divide-y divide-stone-200 sm:hidden">
  {#each busy as day (day.getTime())}
    <li class="flex gap-3 px-3 py-3">
      <div class="w-12 shrink-0 text-center">
        <span class="block text-xl font-bold">{day.getDate()}</span>
        <span class="text-sm text-stone-600">{weekday(day)}</span>
      </div>
      <div class="min-w-0 grow space-y-2">
        {#each on(day) as entry (entry)}
          <a class="block rounded-xl px-3 py-2 {colors[entry.kind]}" href={entry.href}>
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
