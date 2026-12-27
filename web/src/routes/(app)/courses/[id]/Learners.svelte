<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Course, type Learner, type LearnerPage } from '#lib/api.ts';
  import CertificateLink from '#lib/CertificateLink.svelte';
  import Dialog from '#lib/Dialog.svelte';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import PeoplePicker, { type Choice } from '#lib/PeoplePicker.svelte';
  import ProgressBar from '#lib/ProgressBar.svelte';
  import Attempts from './Attempts.svelte';

  let { course }: { course: Course } = $props();

  let list = $state<LearnerPage>();
  let assigning = $state(false);
  let chosen = $state<Choice[]>([]);
  let due = $state('');
  /** The learner whose quiz results are open. */
  let results = $state<Learner>();
  let hasQuiz = $derived(course.chapters.some((c) => c.lessons.some((l) => l.kind === 'quiz')));
  const loading = new Action();
  const assign = new Action();

  const load = (after: number | null) =>
    loading.run(async () => {
      const page = await api<LearnerPage>('GET', `/api/courses/${course.id}/learners?after=${after ?? ''}`);
      list = after && list ? { ...page, learners: [...list.learners, ...page.learners] } : page;
    });
  onMount(() => void load(null));

  const overdue = (l: Learner) => !!l.due_at && !l.completed_at && new Date(l.due_at) < new Date();
  const today = new Date().toLocaleDateString('sv');

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    const ids = (type: Choice['type']) => chosen.filter((c) => c.type === type).map((c) => c.id);
    const ok = await assign.run(() =>
      api('POST', `/api/courses/${course.id}/learners`, {
        user_ids: ids('person'),
        group_ids: ids('group'),
        // The due date includes the whole day, in the time zone of the person assigning.
        due_at: due ? new Date(`${due}T23:59:59`).toISOString() : null,
      }),
    );
    if (!ok) return;
    assigning = false;
    chosen = [];
    await load(null);
  }

  const remove = (l: Learner) =>
    loading.run(async () => {
      await api('DELETE', `/api/courses/${course.id}/learners/${l.id}`);
      list = { ...list!, learners: list!.learners.filter((x) => x.id !== l.id) };
    });
</script>

{#if course.published_at}
  <button class="button" onclick={() => (assigning = true)}>{t('assign')}</button>
{:else}
  <p class="text-stone-700">{t('publish_first')}</p>
{/if}

{#if assigning}
  <Dialog title={t('assign')} onclose={() => (assigning = false)}>
    <form class="mt-5 space-y-4" onsubmit={submit}>
      <PeoplePicker label={t('assign_to')} groups bind:chosen />
      <label class="block">{t('due_date')}<input class="field" type="date" min={today} bind:value={due} /></label>
      {#if assign.error}<p class="text-red-700" role="alert">{assign.error}</p>{/if}
      <div class="flex justify-end gap-3">
        <button type="button" class="button-plain" onclick={() => (assigning = false)}>{t('cancel')}</button>
        <button class="button" disabled={assign.busy || !chosen.length}>{t('assign')}</button>
      </div>
    </form>
  </Dialog>
{/if}

{#if results}<Attempts courseId={course.id} learner={results} onclose={() => (results = undefined)} />{/if}

{#if loading.error}<p class="mt-4 text-red-700" role="alert">{loading.error}</p>{/if}
{#if list}
  <ul class="mt-6 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
    {#each list.learners as l (l.id)}
      <li class="flex flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3">
        <div class="min-w-0 grow basis-56">
          <span class="block font-medium">{l.name}</span>
          <span class="block text-sm break-all text-stone-600">{l.email}</span>
        </div>
        <div class="w-44">
          <ProgressBar
            value={l.lessons_done}
            max={list.lesson_count}
            label={l.completed_at
              ? `${t('my_courses_done')}: ${formatDate(l.completed_at)}`
              : t('progress_of', { done: l.lessons_done, total: list.lesson_count })}
          />
        </div>
        <span class="w-40 text-sm {overdue(l) ? 'font-medium text-red-700' : 'text-stone-600'}">
          {#if l.certificate}<CertificateLink code={l.certificate} of={l.name} />{/if}
          {l.due_at && !l.completed_at ? t(overdue(l) ? 'overdue' : 'due', { date: formatDate(l.due_at) }) : ''}
        </span>
        {#if hasQuiz}
          <button class="link" aria-label="{t('quiz_results')}: {l.name}" onclick={() => (results = l)}>{t('quiz_results')}</button>
        {/if}
        <button class="link" aria-label="{t('remove')}: {l.name}" onclick={() => remove(l)}>{t('remove')}</button>
      </li>
    {:else}
      <li class="px-4 py-10 text-center text-stone-600">{t('no_learners')}</li>
    {/each}
  </ul>
  {#if list.next !== null}
    <button class="button-plain mt-4" disabled={loading.busy} onclick={() => load(list!.next)}>{t('load_more')}</button>
  {/if}
{/if}
