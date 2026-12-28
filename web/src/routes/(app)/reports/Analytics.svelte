<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { i18n, t } from '#lib/i18n.svelte.ts';

  type Day = { day: string; logins: number; completions: number };
  type Overview = { assigned: number; completed: number; overdue: number; days: Day[] };
  const action = new Action();
  let data = $state<Overview>();
  let metric = $state<'logins' | 'completions'>('logins');
  let peak = $derived(Math.max(1, ...(data?.days.map((d) => d[metric]) ?? [])));
  const number = (n: number) => n.toLocaleString(i18n.locale);
  const date = (day: string) => new Date(day + 'T12:00:00').toLocaleDateString(i18n.locale, { month: 'short', day: 'numeric' });
  onMount(() => void action.run(async () => {
    data = await api<Overview>('GET', '/api/reports/analytics');
  }));
</script>

{#if action.error}
  <p role="alert" class="mt-5 text-red-700">{action.error}</p>
{:else if data}
  {const total = $derived(data.assigned)}
  <section class="mt-6 max-w-4xl space-y-6">
    <h2 class="text-lg font-semibold">{t('report_assigned')} · {number(total)}</h2>
    <div class="grid gap-5 sm:grid-cols-3">
      {#each [
        [t('report_progress_completed'), data.completed, 'bg-brand'],
        [t('on_schedule'), total - data.completed - data.overdue, 'bg-sky-600'],
        [t('report_overdue'), data.overdue, 'bg-amber-600']
      ] as [label, value, color] (label)}
        {const fraction = $derived(total ? Number(value) / total : 0)}
        <div>
          <p class="text-sm text-stone-700">{label}</p>
          <p class="my-2 text-2xl font-semibold tabular-nums">{number(Number(value))}
            <span class="text-sm font-normal text-stone-600">{fraction.toLocaleString(i18n.locale, { style: 'percent', maximumFractionDigits: 1 })}</span>
          </p>
          <div class="h-2 overflow-hidden rounded bg-stone-200"><div class="h-full {color}" style:width={fraction * 100 + '%'}></div></div>
        </div>
      {/each}
    </div>
    <div class="rounded-lg border border-stone-300 bg-white p-4 sm:p-6">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="font-semibold">{t('last_fortnight')}</h2>
        <select class="rounded-md border border-stone-300 p-2" bind:value={metric} aria-label={t('activity')}>
          <option value="logins">{t('sign_ins')}</option>
          <option value="completions">{t('report_progress_completed')}</option>
        </select>
      </div>
      <ol class="mt-6 grid grid-cols-7 gap-x-2 gap-y-4 sm:grid-cols-[repeat(14,minmax(0,1fr))]">
        {#each data.days as d (d.day)}
          <li class="flex flex-col items-center text-xs tabular-nums" aria-label={date(d.day) + ' · ' + number(d[metric])}>
            <div class="flex h-36 w-full flex-col items-center justify-end gap-1 border-b border-stone-300">
              <span class="font-medium">{number(d[metric])}</span>
              <div class="w-3/4 max-w-9 rounded-t bg-brand" style:height={d[metric] / peak * 80 + '%'}></div>
            </div>
            <span class="mt-1 text-center text-stone-600">{date(d.day)}</span>
          </li>
        {/each}
      </ol>
    </div>
  </section>
{:else}
  <p class="mt-5" role="status">{t('loading')}</p>
{/if}
