<script lang="ts">
  import { type Entry, weekOf } from '#lib/calendar.ts';
  import { i18n, t } from '#lib/i18n.svelte.ts';

  let { entries, now }: { entries: Entry[]; now: Date } = $props();

  let locale = $derived(i18n.locale === 'vi' ? 'vi-VN' : 'en-GB');
  let dateFormat = $derived<Intl.DateTimeFormatOptions>(
    i18n.locale === 'vi' ? { weekday: 'long', day: '2-digit', month: '2-digit' } : { weekday: 'long', day: 'numeric', month: 'long' },
  );
  let week = $derived(weekOf(now).map((day) => ({ day, list: entries.filter((e) => e.date.toDateString() === day.toDateString()) })));
  let busy = $derived(week.filter(({ list }) => list.length));
</script>

<section class="panel" aria-labelledby="week">
  <div class="flex flex-wrap items-baseline justify-between gap-x-4">
    <h2 id="week" class="text-lg font-bold">{t('this_week')}</h2>
    <a class="link underline" href="/calendar">{t('whole_month')}</a>
  </div>
  <ol class="mt-4 grid grid-cols-7 gap-1 md:gap-2" aria-hidden="true">
    {#each week as { day, list } (day.getTime())}
      {const today = $derived(day.toDateString() === now.toDateString())}
      <li
        class="rounded-xl py-2.5 text-center {today ? 'bg-pine-600 text-white' : list.length ? 'bg-amber-200 text-amber-800' : ''}"
      >
        <span class="block text-[0.8125rem] {today || list.length ? '' : 'text-stone-600'}">{day.toLocaleDateString(locale, { weekday: 'short' })}</span>
        <span class="block text-lg font-bold">{day.getDate()}</span>
      </li>
    {/each}
  </ol>
  <ul class="mt-4 space-y-2.5">
    {#each busy as { day, list } (day.getTime())}
      {#each list as entry (entry)}
        <li class="flex gap-2.5">
          <span class="mt-1.5 size-3 shrink-0 rounded-[4px] bg-amber-400" aria-hidden="true"></span>
          <span class="wrap-anywhere">
            <span class="inline-block first-letter:uppercase">{day.toLocaleDateString(locale, dateFormat)}:</span>
            {t(`calendar_${entry.kind}`).toLocaleLowerCase(locale)}
            <a class="font-semibold underline-offset-2 hover:underline" href={entry.href}>{entry.name}</a>
          </span>
        </li>
      {/each}
    {:else}
      <li class="text-stone-600">{t('week_empty')}</li>
    {/each}
  </ul>
</section>
