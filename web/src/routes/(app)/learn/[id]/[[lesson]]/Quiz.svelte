<script lang="ts">
  import { untrack } from 'svelte';
  import { invalidateAll } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Attempt, type MyQuiz } from '#lib/api.ts';
  import { formatTime, t } from '#lib/i18n.svelte.ts';
  import QuizPaper from './QuizPaper.svelte';
  import QuizResult from './QuizResult.svelte';

  let { path, quiz }: { path: string; quiz: MyQuiz } = $props();

  let attempt = $state<Attempt>();
  const action = new Action();
  let open = $derived(quiz.attempts.some((a) => !a.submitted_at));
  let left = $derived(quiz.max_attempts ? quiz.max_attempts - quiz.used : Infinity);
  let submitted = $derived(quiz.attempts.filter((a) => a.submitted_at));

  const start = () =>
    action.run(async () => {
      attempt = await api<Attempt>('POST', `${path}/attempts`);
    });
  const view = (id: number) =>
    action.run(async () => {
      attempt = await api<Attempt>('GET', `/api/my/attempts/${id}`);
    });

  async function finished(result: Attempt) {
    attempt = result;
    await invalidateAll();
    scrollTo({ top: 0 });
  }

  // After a reload, go straight back to the open attempt.
  if (untrack(() => open)) start();
</script>

{#if attempt && !attempt.submitted_at}
  {#key attempt.id}<QuizPaper {attempt} onfinish={finished} />{/key}
{:else}
  {#if attempt}<QuizResult {attempt} />{/if}
  <ul class="mt-4 space-y-1 text-stone-700">
    <li>{t('quiz_questions_count', { count: quiz.questions })}</li>
    <li>{t('quiz_pass', { score: quiz.pass_score })}</li>
    {#if quiz.time_limit}<li>{t('quiz_time', { minutes: quiz.time_limit })}</li>{/if}
    {#if quiz.max_attempts}<li>{t('quiz_attempts_left', { count: Math.max(0, left) })}</li>{/if}
  </ul>
  {#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
  {#if open || left > 0}
    <button class="button mt-5" disabled={action.busy} onclick={start}>
      {t(open ? 'quiz_continue' : submitted.length ? 'quiz_again' : 'quiz_start')}
    </button>
  {:else if !submitted.some((a) => a.passed)}
    <p class="mt-5 text-stone-700">{t('quiz_none_left')}</p>
  {/if}
  {#if submitted.length}
    <h2 class="mt-8 font-semibold">{t('quiz_history')}</h2>
    <ul class="mt-2 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
      {#each submitted.toReversed() as a (a.id)}
        <li class="flex flex-wrap items-center gap-x-5 gap-y-1 px-4 py-2">
          <span class="grow">{t(a.passed ? 'quiz_passed' : 'quiz_failed', { score: a.score ?? 0 })}</span>
          <span class="text-sm text-stone-600">{formatTime(a.submitted_at!)}</span>
          <button class="link" onclick={() => view(a.id)}>{t('quiz_view')}</button>
        </li>
      {/each}
    </ul>
  {/if}
{/if}
