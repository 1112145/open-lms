<script lang="ts">
  import { untrack } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  const { days, overdue_every, from_hour, time_zone } = untrack(() => data.reminders);
  let form = $state({ days, overdue_every });
  let saved = $state(false);
  const action = new Action();
  /** The usual choices, and whatever else was set through the API. */
  const sorted = (...values: number[]) => [...new Set(values)].sort((a, b) => b - a);
  const dayChoices = sorted(30, 14, 7, 3, 1, 0, ...days);
  const everyChoices = sorted(14, 7, 3, 1, 0, overdue_every).reverse();

  const before = (day: number) =>
    day > 1 ? t('remind_days', { count: day }) : t(day ? 'remind_day' : 'remind_today');
  const every = (count: number) => (count > 1 ? t('every_days', { count }) : t(count ? 'every_day' : 'never'));

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    saved = await action.run(() => api('PUT', '/api/settings/reminders', form));
  }
</script>

<svelte:head><title>{t('reminders')} · {brand.name}</title></svelte:head>

<form class="mt-6 max-w-lg space-y-6" onsubmit={submit} oninput={() => (saved = false)}>
  <fieldset>
    <legend class="font-semibold">{t('remind_before')}</legend>
    <div class="mt-2 grid gap-2 sm:grid-cols-2">
      {#each dayChoices as day (day)}
        <label class="flex items-center gap-2"><input type="checkbox" value={day} bind:group={form.days} />{before(day)}</label>
      {/each}
    </div>
  </fieldset>
  <div>
    <label class="block font-semibold">{t('remind_overdue')}
      <select class="field font-normal" aria-describedby="overdue-hint" bind:value={form.overdue_every}>
        {#each everyChoices as count (count)}<option value={count}>{every(count)}</option>{/each}
      </select>
    </label>
    <p id="overdue-hint" class="mt-1 text-sm text-stone-600">{t('remind_overdue_hint')}</p>
  </div>
  <p class="text-stone-600">{t('remind_time', { hour: `${from_hour}:00`, zone: time_zone })}</p>
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <div class="flex items-center gap-4">
    <button class="button" disabled={action.busy}>{t('save')}</button>
    {#if saved}<span class="text-brand-dark" role="status">{t('saved')}</span>{/if}
  </div>
</form>
