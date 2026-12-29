<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import ReportForm from './ReportForm.svelte';
  import { describeContent, describeRecipients, describeSchedule, type SavedReport } from './saved.ts';

  let { everyone }: { everyone: boolean } = $props();

  let reports = $state.raw<SavedReport[]>();
  let editing = $state<SavedReport | 'new'>();
  let notice = $state('');
  const action = new Action();

  const load = async () => {
    reports = (await api<{ reports: SavedReport[] }>('GET', '/api/reports/saved')).reports;
  };
  onMount(() => void action.run(load));

  async function saved() {
    await load();
    editing = undefined;
  }

  function send(r: SavedReport) {
    notice = '';
    void action.run(async () => {
      await api('POST', `/api/reports/saved/${r.id}/send`);
      notice = t('report_on_its_way', { name: r.name });
    });
  }

  function remove(r: SavedReport) {
    if (!confirm(t('confirm_delete', { name: r.name }))) return;
    notice = '';
    void action.run(async () => {
      await api('DELETE', `/api/reports/saved/${r.id}`);
      await load();
    });
  }
</script>

<div class="mt-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
  <p class="max-w-prose text-stone-600">{t('saved_reports_hint')}{everyone ? '' : ` ${t('saved_reports_own')}`}</p>
  <button class="button" onclick={() => (editing = 'new')}><Icon name="plus" weight={2.2} />{t('new_report')}</button>
</div>
{#if editing}<ReportForm report={editing === 'new' ? undefined : editing} onsaved={saved} onclose={() => (editing = undefined)} />{/if}

{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
{#if notice}<p class="mt-4 text-brand-dark" role="status">{notice}</p>{/if}
{#if reports}
  <ul class="card mt-6 divide-y divide-stone-200">
    {#each reports as r (r.id)}
      <li class="flex flex-wrap items-start justify-between gap-x-8 gap-y-3 px-5 py-4 md:px-6">
        <div class="min-w-0 grow basis-80">
          <h2 class="text-lg font-bold wrap-anywhere">{r.name}</h2>
          <p>{describeContent(r)}</p>
          <p class="text-sm text-stone-600">{describeSchedule(r)}</p>
          {#if r.recipients.length}<p class="text-sm text-stone-600">{describeRecipients(r)}</p>{/if}
          {#if everyone}<p class="text-sm text-stone-600">{t('report_owner', r.owner)}</p>{/if}
          {#if r.stopped}
            <p class="mt-2 rounded-xl bg-amber-50 px-3 py-2 text-amber-900">{t('report_stopped', r.owner)}</p>
          {:else if r.every !== 'never' && !r.recipients.length}
            <p class="mt-2 rounded-xl bg-amber-50 px-3 py-2 text-amber-900">{t('report_no_recipients')}</p>
          {/if}
        </div>
        <div class="flex flex-wrap gap-x-5 gap-y-2">
          {#if !r.stopped}
            <a class="link" href="/api/reports/saved/{r.id}/file" download aria-label="{t('download')}: {r.name}">{t('download')}</a>
            {#if r.recipients.length}
              <button class="link" disabled={action.busy} aria-label="{t('send_now')}: {r.name}" onclick={() => send(r)}>{t('send_now')}</button>
            {/if}
            <button class="link" aria-label="{t('edit')}: {r.name}" onclick={() => (editing = r)}>{t('edit')}</button>
          {/if}
          <button class="link" disabled={action.busy} aria-label="{t('delete')}: {r.name}" onclick={() => remove(r)}>{t('delete')}</button>
        </div>
      </li>
    {:else}
      <li class="px-4 py-10 text-center">
        <p class="font-semibold">{t('no_saved_reports')}</p>
        <p class="mt-1 text-stone-600">{t('no_saved_reports_hint')}</p>
      </li>
    {/each}
  </ul>
{/if}
