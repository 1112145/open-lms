<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';

  let { by }: { by: 'courses' | 'people' | 'groups' } = $props();

  type Row = { id: number; name: string; email?: string; assigned: number; completed: number; overdue: number };
  type Page = { rows: Row[]; next: number | null };
  let list = $state<Page>();
  const action = new Action();

  const load = () =>
    action.run(async () => {
      const page = await api<Page>('GET', `/api/reports/${by}?after=${list?.next ?? ''}`);
      list = { rows: [...(list?.rows ?? []), ...page.rows], next: page.next };
    });
  onMount(() => void load());

  let filter = $derived({ courses: 'course', people: 'user', groups: 'group' }[by]);
  const percent = (r: Row) => (r.assigned ? `${Math.floor((100 * r.completed) / r.assigned)}%` : '–');
</script>

<p class="mt-5 flex flex-wrap gap-x-5 gap-y-2">
  <a class="link" href="/api/reports/export?format=xlsx" download>{t('export_excel')}</a>
  <a class="link" href="/api/reports/export?format=csv" download>{t('export_csv')}</a>
</p>
{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
{#if list?.rows.length}
  <!-- Rows become cards on narrow screens. -->
  <table class="mt-4 block w-full rounded-lg border border-stone-300 bg-white text-left sm:table">
    <thead class="hidden border-b border-stone-300 text-sm text-stone-600 sm:table-header-group">
      <tr>
        <th class="px-4 py-3 font-medium">{t(by === 'courses' ? 'courses' : by === 'groups' ? 'groups' : 'name')}</th>
        {#each ['report_assigned', 'my_courses_done', 'report_overdue', 'report_completion'] as const as label (label)}
          <th class="px-4 py-3 text-right font-medium">{t(label)}</th>
        {/each}
        <th class="px-4 py-3"><span class="sr-only">{t('download')}</span></th>
      </tr>
    </thead>
    <tbody class="block divide-y divide-stone-200 sm:table-row-group">
      {#each list.rows as row (row.id)}
        <tr class="flex flex-wrap gap-x-4 gap-y-1 px-4 py-3 sm:table-row">
          <td class="w-full min-w-0 sm:w-auto sm:px-4 sm:py-3">
            <span class="block font-medium">{row.name}</span>
            {#if row.email}<span class="block text-sm break-all text-stone-600">{row.email}</span>{/if}
          </td>
          <td class="tabular-nums sm:px-4 sm:text-right"><span class="mr-1 text-sm text-stone-600 sm:hidden">{t('report_assigned')} </span>{row.assigned}</td>
          <td class="tabular-nums sm:px-4 sm:text-right"><span class="mr-1 text-sm text-stone-600 sm:hidden">{t('my_courses_done')} </span>{row.completed}</td>
          <td class="tabular-nums sm:px-4 sm:text-right {row.overdue ? 'font-medium text-red-700' : ''}"><span class="mr-1 text-sm font-normal text-stone-600 sm:hidden">{t('report_overdue')} </span>{row.overdue}</td>
          <td class="tabular-nums sm:px-4 sm:text-right">{percent(row)}</td>
          <td class="ml-auto sm:px-4 sm:text-right">
            <a class="link" aria-label="{t('report_details')}: {row.name}" href="/api/reports/export?format=xlsx&{filter}={row.id}" download>Excel</a>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
  {#if list.next !== null}
    <button class="button-plain mt-4" disabled={action.busy} onclick={load}>{t(action.busy ? 'loading' : 'load_more')}</button>
  {/if}
{:else if list}
  <p class="mt-6 text-stone-600">{t('report_empty')}</p>
{/if}
