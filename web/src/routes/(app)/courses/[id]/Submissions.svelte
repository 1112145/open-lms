<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type SubmissionPage } from '#lib/api.ts';
  import { formatTime, t } from '#lib/i18n.svelte.ts';
  import SearchBox from '#lib/SearchBox.svelte';
  import Tabs from '#lib/Tabs.svelte';

  let { courseId, graded }: { courseId: number; graded: boolean } = $props();

  let list = $state.raw<SubmissionPage>();
  let query = $state('');
  const action = new Action();
  const load = (q: string, from = '') =>
    api<SubmissionPage>('GET', `/api/courses/${courseId}/submissions?graded=${graded}&q=${encodeURIComponent(q)}&from=${from}`);
  onMount(() => {
    void action.run(async () => {
      list = await load('');
    });
  });

  const more = () =>
    action.run(async () => {
      const page = await load(query, String(list!.next));
      list = { submissions: [...list!.submissions, ...page.submissions], next: page.next };
    });
</script>

<Tabs
  label={t('submissions')}
  tabs={[false, true].map((value) => ({ href: `?tab=submissions${value ? '&graded=true' : ''}`, label: t(value ? 'graded' : 'to_grade'), current: value === graded }))}
/>
<div class="mt-5"><SearchBox label={t('find_learners')} bind:query search={load} onresult={(page) => (list = page)} /></div>
{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
{#if list}
  <ul class="card mt-4 divide-y divide-stone-200">
    {#each list.submissions as s (s.id)}
      <li class="flex flex-wrap items-center gap-x-6 gap-y-1 px-5 py-3.5">
        <div class="min-w-0 grow basis-56">
          <a class="link" href="/courses/{courseId}/submissions/{s.id}">{s.name}</a>
          <span class="block text-sm break-all text-stone-600">{s.email}</span>
        </div>
        <div class="min-w-0 grow basis-56">
          <span class="block">{s.lesson}</span>
          <span class="block text-sm text-stone-600">{t('work_time', { time: formatTime(s.submitted_at) })}</span>
        </div>
        {#if s.score !== null}
          <span class="w-32 text-sm {s.passed ? 'text-brand-dark' : 'text-amber-900'}">{t(s.passed ? 'quiz_passed' : 'quiz_failed', { score: s.score })}</span>
        {/if}
      </li>
    {:else}
      <li class="px-4 py-10 text-center text-stone-600">{t(query ? 'no_results' : graded ? 'nothing_graded' : 'nothing_to_grade')}</li>
    {/each}
  </ul>
  {#if list.next !== null}
    <button class="button-plain mt-4" disabled={action.busy} onclick={more}>{t(action.busy ? 'loading' : 'load_more')}</button>
  {/if}
{/if}
