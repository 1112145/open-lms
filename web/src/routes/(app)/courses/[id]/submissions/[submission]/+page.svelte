<script lang="ts">
  import { beforeNavigate, goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { formatTime, t } from '#lib/i18n.svelte.ts';
  import WorkContent from '#lib/WorkContent.svelte';
  import WorkGrade from '#lib/WorkGrade.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let submission = $derived(data.submission);
  let work = $derived(submission.work.find((w) => w.id === data.id)!);
  let others = $derived(submission.work.filter((w) => w !== work));
  // A pass is final, and only the newest work counts.
  let open = $derived(!work.passed && !work.archived && work === submission.work[0]);
  let list = $derived(`/courses/${data.courseId}?tab=submissions`);

  let score = $derived<number | null | undefined>(work.score);
  let feedback = $derived(work.feedback);
  /** The work whose grade has been saved. */
  let saved: number | undefined;
  const action = new Action();

  beforeNavigate((navigation) => {
    if (saved === data.id || ((score ?? null) === work.score && feedback === work.feedback)) return;
    // Closing the tab makes the browser ask in its own words.
    if (navigation.willUnload || !confirm(t('unsaved'))) navigation.cancel();
  });

  function save(event: SubmitEvent) {
    event.preventDefault();
    void action.run(async () => {
      const { next } = await api<{ next: number | null }>('PUT', `${data.path}/grade`, {
        submitted_at: work.submitted_at,
        score,
        feedback,
      });
      saved = data.id;
      await goto(next ? `/courses/${data.courseId}/submissions/${next}` : list);
    });
  }
</script>

<svelte:head><title>{submission.lesson} · {submission.learner.name}</title></svelte:head>

<p><a class="link" href={list}>← {t('submissions')}</a></p>
<h1 class="mt-2 text-2xl font-semibold">{submission.learner.name}</h1>
<p class="wrap-anywhere text-stone-600">{submission.lesson} · {submission.learner.email}</p>

<div class="mt-6 grid gap-8 lg:grid-cols-[minmax(0,1fr)_20rem]">
  <div class="min-w-0 space-y-6">
    <details class="rounded-lg border border-stone-300 bg-white">
      <summary class="px-5 py-3 font-medium">{t('instructions')}</summary>
      <!-- The server has removed everything unsafe from this text. -->
      <div class="prose max-w-prose px-5 pb-5">{@html submission.instructions}</div>
    </details>
    <section class="rounded-lg border border-stone-300 bg-white p-5">
      <p class="mb-4 text-sm text-stone-600">
        {t('work_time', { time: formatTime(work.submitted_at) })}{#if work.archived}. {t('work_archived')}{/if}
      </p>
      <WorkContent {work} preview />
    </section>
    {#if others.length}
      <details>
        <summary class="font-medium">{t('other_work', { count: others.length })}</summary>
        <ol class="mt-3 space-y-4">
          {#each others as w (w.id)}
            <li class="space-y-4 rounded-lg border border-stone-300 bg-white p-5">
              <p class="text-sm text-stone-600">
                {t('work_time', { time: formatTime(w.submitted_at) })}{#if w.archived}. {t('work_archived')}{/if}
              </p>
              <WorkContent work={w} />
              <WorkGrade work={w} />
            </li>
          {/each}
        </ol>
      </details>
    {/if}
  </div>
  <div class="min-w-0">
    {#if open}
      <form class="space-y-4 lg:sticky lg:top-6" onsubmit={save}>
        <div>
          <label class="block">{t('score')}
            <input class="field" type="number" min="0" max="100" required aria-describedby="score-hint" bind:value={score} />
          </label>
          <p id="score-hint" class="mt-1 text-sm text-stone-600">
            {(score ?? -1) >= submission.pass_score ? t('score_passes') : t('score_fails', { score: submission.pass_score })}
          </p>
        </div>
        <label class="block">{t('feedback')}
          <textarea class="field" rows="6" maxlength="10000" bind:value={feedback}></textarea>
        </label>
        {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
        <button class="button" disabled={action.busy}>{t('save_grade')}</button>
      </form>
    {:else}
      <WorkGrade {work} />
    {/if}
  </div>
</div>
