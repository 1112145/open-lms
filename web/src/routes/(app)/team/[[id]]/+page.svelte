<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { api, type TeamPage } from '#lib/api.ts';
  import Back from '#lib/Back.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import CertificateLink from '#lib/CertificateLink.svelte';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import { waitsForGrade } from '#lib/progress.ts';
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

  type Item = { due_at: string | null; completed_at: string | null; handed_in: boolean; certificate?: string };
</script>

<svelte:head><title>{person?.name ?? t('my_team')} · {brand.name}</title></svelte:head>

{#snippet progress(title: string, of: Item, value: number, max: number, label: string)}
  {const late = $derived(!!of.due_at && !of.completed_at && !of.handed_in && new Date(of.due_at) < new Date())}
  <li class="flex flex-wrap items-center gap-x-6 gap-y-2 px-5 py-3.5">
    <span class="min-w-0 grow basis-56 font-semibold">{title}</span>
    <div class="w-44">
      <ProgressBar {value} {max} label={of.completed_at ? `${t('my_courses_done')}: ${formatDate(of.completed_at)}` : label} />
    </div>
    <span class="w-40 text-sm {late ? 'font-semibold text-red-700' : 'text-stone-600'}">
      {#if of.certificate}<CertificateLink code={of.certificate} of={title} />{/if}
      {#if of.completed_at}{:else if of.handed_in}{t('handed_in')}{:else if of.due_at}{t(late ? 'overdue' : 'due', { date: formatDate(of.due_at) })}{/if}
    </span>
  </li>
{/snippet}

{#if person}
  <Back href="/team" label={t('my_team')} />
  <h1 class="page-title">{person.name}</h1>
  <p class="break-all text-stone-600">{person.email}</p>
  {#if person.paths.length}
    <h2 class="mt-6 text-lg font-bold">{t('paths')}</h2>
    <ul class="card mt-3 divide-y divide-stone-200">
      {#each person.paths as p (p.id)}
        {const done = $derived(p.course_ids.filter((id) => person.courses.find((c) => c.id === id)?.completed_at).length)}
        {const total = $derived(p.course_ids.length)}
        {@render progress(p.name, { ...p, handed_in: waitsForGrade(p, person.courses) }, done, total, t('progress_courses', { done, total }))}
      {/each}
    </ul>
  {/if}
  <h2 class="mt-6 text-lg font-bold">{t('courses')}</h2>
  <ul class="card mt-3 divide-y divide-stone-200">
    {#each person.courses as c (c.id)}
      {@render progress(c.title, c, c.lessons_done, c.lesson_count, t('progress_of', { done: c.lessons_done, total: c.lesson_count }))}
    {:else}
      <li class="px-4 py-8 text-center text-stone-600">{t('team_no_courses')}</li>
    {/each}
  </ul>
  {#if team.rows.length}<h2 class="mt-8 text-lg font-bold">{t('team_of', { name: person.name })}</h2>{/if}
{:else}
  <div class="flex flex-wrap items-center gap-x-5 gap-y-3">
    <h1 class="page-title mr-auto">{t('my_team')}</h1>
    {#if team.rows.length}
      <a class="link inline-flex min-h-11 items-center gap-2" href="/api/team/export?format=xlsx" download><Icon name="download" />{t('export_excel')}</a>
      <a class="link inline-flex min-h-11 items-center gap-2" href="/api/team/export?format=csv" download><Icon name="download" />{t('export_csv')}</a>
    {/if}
  </div>
  {#if !team.rows.length}<p class="card mt-6 px-5 py-14 text-center text-stone-600">{t('team_empty')}</p>{/if}
{/if}

{#if team.rows.length}
  <ProgressTable heading={t('name')} rows={team.rows}>
    {#snippet name(row)}
      <a class="font-semibold underline-offset-2 hover:underline" href="/team/{row.id}">{row.name}</a>
      {#if row.disabled}<span class="ml-2 text-sm text-red-700">{t('disabled')}</span>{/if}
      {#if row.reports}<span class="ml-2 text-sm text-stone-600">{t('team_reports', { count: row.reports })}</span>{/if}
    {/snippet}
  </ProgressTable>
{/if}
{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
{#if team.next !== null}
  <button class="button-plain mt-4" disabled={action.busy} onclick={more}>{t(action.busy ? 'loading' : 'load_more')}</button>
{/if}
