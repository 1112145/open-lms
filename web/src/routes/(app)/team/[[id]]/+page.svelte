<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { api, type TeamPage } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import CertificateLink from '#lib/CertificateLink.svelte';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import ProgressBar from '#lib/ProgressBar.svelte';
  import ProgressTable from '#lib/ProgressTable.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  /** Someone in the team whose courses are shown, or null for the user's own team. */
  let person = $derived(data.person);
  let team = $derived(data.team);
  const action = new Action();

  const more = () =>
    action.run(async () => {
      const page = await api<TeamPage>('GET', `/api/team?of=${person?.id ?? ''}&after=${team.next}`);
      team = { rows: [...team.rows, ...page.rows], next: page.next };
    });

  const overdue = (due: string) => new Date(due) < new Date();
</script>

<svelte:head><title>{person?.name ?? t('my_team')} · {brand.name}</title></svelte:head>

{#if person}
  <p><a class="link" href="/team">← {t('my_team')}</a></p>
  <h1 class="mt-2 text-2xl font-semibold">{person.name}</h1>
  <p class="break-all text-stone-600">{person.email}</p>
  <h2 class="mt-6 text-lg font-semibold">{t('courses')}</h2>
  <ul class="mt-3 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
    {#each person.courses as c (c.id)}
      <li class="flex flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3">
        <span class="min-w-0 grow basis-56 font-medium">{c.title}</span>
        <div class="w-44">
          <ProgressBar
            value={c.lessons_done}
            max={c.lesson_count}
            label={c.completed_at
              ? `${t('my_courses_done')}: ${formatDate(c.completed_at)}`
              : t('progress_of', { done: c.lessons_done, total: c.lesson_count })}
          />
        </div>
        <span class="w-40 text-sm {c.due_at && overdue(c.due_at) ? 'font-medium text-red-700' : 'text-stone-600'}">
          {#if c.certificate}<CertificateLink code={c.certificate} of={c.title} />{/if}
          {c.due_at && !c.completed_at ? t(overdue(c.due_at) ? 'overdue' : 'due', { date: formatDate(c.due_at) }) : ''}
        </span>
      </li>
    {:else}
      <li class="px-4 py-8 text-center text-stone-600">{t('team_no_courses')}</li>
    {/each}
  </ul>
  {#if team.rows.length}<h2 class="mt-8 text-lg font-semibold">{t('team_of', { name: person.name })}</h2>{/if}
{:else}
  <div class="flex flex-wrap items-center gap-x-5 gap-y-3">
    <h1 class="mr-auto text-2xl font-semibold">{t('my_team')}</h1>
    {#if team.rows.length}
      <a class="link" href="/api/team/export?format=xlsx" download>{t('export_excel')}</a>
      <a class="link" href="/api/team/export?format=csv" download>{t('export_csv')}</a>
    {/if}
  </div>
  {#if !team.rows.length}<p class="mt-6 text-stone-600">{t('team_empty')}</p>{/if}
{/if}

{#if team.rows.length}
  <ProgressTable heading={t('name')} rows={team.rows}>
    {#snippet name(row)}
      <a class="link" href="/team/{row.id}">{row.name}</a>
      {#if row.disabled}<span class="ml-2 text-sm text-red-700">{t('disabled')}</span>{/if}
      {#if row.reports}<span class="ml-2 text-sm text-stone-600">{t('team_reports', { count: row.reports })}</span>{/if}
    {/snippet}
  </ProgressTable>
{/if}
{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
{#if team.next !== null}
  <button class="button-plain mt-4" disabled={action.busy} onclick={more}>{t(action.busy ? 'loading' : 'load_more')}</button>
{/if}
