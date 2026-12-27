<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import ProgressTable, { type ProgressRow } from '#lib/ProgressTable.svelte';

  let { by }: { by: 'courses' | 'paths' | 'people' | 'groups' } = $props();

  type Page = { rows: ProgressRow[]; next: number | null };
  let list = $state<Page>();
  const action = new Action();

  const load = () =>
    action.run(async () => {
      const page = await api<Page>('GET', `/api/reports/${by}?after=${list?.next ?? ''}`);
      list = { rows: [...(list?.rows ?? []), ...page.rows], next: page.next };
    });
  onMount(() => void load());

  let filter = $derived({ courses: 'course', paths: 'path', people: 'user', groups: 'group' }[by]);
</script>

<p class="mt-5 flex flex-wrap gap-x-5 gap-y-2">
  <a class="link" href="/api/reports/export?format=xlsx" download>{t('export_excel')}</a>
  <a class="link" href="/api/reports/export?format=csv" download>{t('export_csv')}</a>
</p>
{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
{#if list?.rows.length}
  <ProgressTable heading={t(by === 'people' ? 'name' : by)} rows={list.rows}>
    {#snippet action(row)}
      <a class="link" aria-label="{t('report_details')}: {row.name}" href="/api/reports/export?format=xlsx&{filter}={row.id}" download>Excel</a>
    {/snippet}
  </ProgressTable>
  {#if list.next !== null}
    <button class="button-plain mt-4" disabled={action.busy} onclick={load}>{t(action.busy ? 'loading' : 'load_more')}</button>
  {/if}
{:else if list}
  <p class="mt-6 text-stone-600">{t('report_empty')}</p>
{/if}
