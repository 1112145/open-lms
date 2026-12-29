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
    /** The name of the last row, which adds up all others. */
    total?: string;
  };
  let { heading, rows, name, action, total }: Props = $props();

  type Counts = Pick<ProgressRow, 'assigned' | 'completed' | 'overdue'>;
  const percent = (r: Counts) => (r.assigned ? Math.floor((100 * r.completed) / r.assigned) : 0);
  const sum = (key: keyof Counts) => rows.reduce((all, r) => all + r[key], 0);
</script>

{#snippet counts(of: Counts)}
  <td class="tabular-nums max-lg:order-1 lg:px-4 lg:text-right"><span class="mr-1 text-sm font-normal text-stone-600 lg:hidden">{t('report_assigned')} </span>{of.assigned}</td>
  <td class="tabular-nums max-lg:order-1 lg:px-4 lg:text-right"><span class="mr-1 text-sm font-normal text-stone-600 lg:hidden">{t('my_courses_done')} </span>{of.completed}</td>
  <td class="tabular-nums max-lg:order-1 lg:px-4 lg:text-right">
    <span class="mr-1 text-sm font-normal text-stone-600 lg:hidden">{t('report_overdue')} </span><span
      class={of.overdue ? 'inline-block min-w-8 rounded-lg bg-amber-200 px-2 py-0.5 text-center font-bold text-amber-900' : 'text-stone-600'}>{of.overdue}</span
    >
  </td>
  <td class="tabular-nums max-lg:order-1 max-lg:grow max-lg:basis-48 lg:w-[28%] lg:px-4">
    {#if of.assigned}
      <div class="flex items-center gap-3">
        <div class="h-2.5 min-w-20 grow overflow-hidden rounded-full bg-stone-200" aria-hidden="true">
          <div class="h-full rounded-full bg-brand" style:width="{percent(of)}%"></div>
        </div>
        <span class="w-11 text-right font-semibold">{percent(of)}%</span>
      </div>
    {:else}<span class="block text-right text-stone-600 max-lg:hidden">–</span>{/if}
  </td>
{/snippet}

<!-- Rows become cards on narrow screens. -->
<table class="card mt-6 block w-full overflow-hidden text-left lg:table">
  <thead class="hidden text-sm text-stone-600 lg:table-header-group">
    <tr>
      <th class="py-3.5 pr-4 pl-6 font-semibold">{heading}</th>
      {#each ['report_assigned', 'my_courses_done', 'report_overdue'] as const as label (label)}
        <th class="px-4 py-3.5 text-right font-semibold">{t(label)}</th>
      {/each}
      <th class="px-4 py-3.5 font-semibold last:pr-6">{t('report_completion')}</th>
      {#if action}<th class="py-3.5 pr-6 pl-4"><span class="sr-only">{t('download')}</span></th>{/if}
    </tr>
  </thead>
  <tbody class="block lg:table-row-group">
    {#each rows as row (row.id)}
      <tr class="flex flex-wrap items-center gap-x-4 gap-y-2 border-stone-200 px-5 py-4 not-first:border-t lg:table-row lg:border-t">
        <td class="min-w-0 lg:w-auto lg:py-4 lg:pr-4 lg:pl-6 {action ? 'w-[calc(100%-6rem)]' : 'w-full'}">
          {#if name}{@render name(row)}{:else}<span class="block font-semibold wrap-anywhere">{row.name}</span>{/if}
          {#if row.email}<span class="block text-sm break-all text-stone-600">{row.email}</span>{/if}
        </td>
        {@render counts(row)}
        {#if action}<td class="ml-auto lg:pr-6 lg:pl-4 lg:text-right">{@render action(row)}</td>{/if}
      </tr>
    {/each}
  </tbody>
  {#if total && rows.length > 1}
    <tfoot class="block bg-stone-100 font-bold lg:table-footer-group">
      <tr class="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-4 lg:table-row">
        <th class="w-full font-bold lg:w-auto lg:py-4 lg:pr-4 lg:pl-6">{total}</th>
        {@render counts({ assigned: sum('assigned'), completed: sum('completed'), overdue: sum('overdue') })}
        {#if action}<td class="max-lg:hidden"></td>{/if}
      </tr>
    </tfoot>
  {/if}
</table>
