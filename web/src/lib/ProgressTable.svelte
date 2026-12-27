<script lang="ts" module>
  export type ProgressRow = {
    id: number;
    name: string;
    email?: string;
    assigned: number;
    completed: number;
    overdue: number;
  };
</script>

<script lang="ts" generics="T extends ProgressRow">
  import type { Snippet } from 'svelte';
  import { t } from './i18n.svelte.ts';

  type Props = {
    heading: string;
    rows: T[];
    /** Replaces the plain name. */
    name?: Snippet<[T]>;
    /** What can be done with a row, in the last column. */
    action?: Snippet<[T]>;
  };
  let { heading, rows, name, action }: Props = $props();

  const percent = (r: T) => (r.assigned ? `${Math.floor((100 * r.completed) / r.assigned)}%` : '–');
</script>

<!-- Rows become cards on narrow screens. -->
<table class="mt-4 block w-full rounded-lg border border-stone-300 bg-white text-left sm:table">
  <thead class="hidden border-b border-stone-300 text-sm text-stone-600 sm:table-header-group">
    <tr>
      <th class="px-4 py-3 font-medium">{heading}</th>
      {#each ['report_assigned', 'my_courses_done', 'report_overdue', 'report_completion'] as const as label (label)}
        <th class="px-4 py-3 text-right font-medium">{t(label)}</th>
      {/each}
      {#if action}<th class="px-4 py-3"><span class="sr-only">{t('download')}</span></th>{/if}
    </tr>
  </thead>
  <tbody class="block divide-y divide-stone-200 sm:table-row-group">
    {#each rows as row (row.id)}
      <tr class="flex flex-wrap gap-x-4 gap-y-1 px-4 py-3 sm:table-row">
        <td class="w-full min-w-0 sm:w-auto sm:px-4 sm:py-3">
          {#if name}{@render name(row)}{:else}<span class="block font-medium">{row.name}</span>{/if}
          {#if row.email}<span class="block text-sm break-all text-stone-600">{row.email}</span>{/if}
        </td>
        <td class="tabular-nums sm:px-4 sm:text-right"><span class="mr-1 text-sm text-stone-600 sm:hidden">{t('report_assigned')} </span>{row.assigned}</td>
        <td class="tabular-nums sm:px-4 sm:text-right"><span class="mr-1 text-sm text-stone-600 sm:hidden">{t('my_courses_done')} </span>{row.completed}</td>
        <td class="tabular-nums sm:px-4 sm:text-right {row.overdue ? 'font-medium text-red-700' : ''}"><span class="mr-1 text-sm font-normal text-stone-600 sm:hidden">{t('report_overdue')} </span>{row.overdue}</td>
        <td class="tabular-nums sm:px-4 sm:text-right">{percent(row)}</td>
        {#if action}<td class="ml-auto sm:px-4 sm:text-right">{@render action(row)}</td>{/if}
      </tr>
    {/each}
  </tbody>
</table>
