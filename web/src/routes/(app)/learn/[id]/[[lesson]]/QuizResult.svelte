<script lang="ts">
  import { blank, type Attempt } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';

  let { attempt }: { attempt: Attempt } = $props();

  /** True or false is the only solution that depends on the language. */
  const solution = (i: number) => {
    const words = attempt.review![i]!.solution;
    if (attempt.questions[i]!.type !== 'true_false') return words.join('; ');
    return t(words[0] === 'true' ? 'answer_true' : 'answer_false');
  };
</script>

<p
  role="status"
  class="rounded-md p-4 text-lg font-semibold {attempt.passed ? 'bg-brand-soft text-brand-dark' : 'bg-amber-100 text-amber-950'}"
>
  {t(attempt.passed ? 'quiz_passed' : 'quiz_failed', { score: attempt.score ?? 0 })}
</p>
{#if attempt.review}
  <ol class="mt-4 space-y-3">
    {#each attempt.review as { points }, i (i)}
      <li class="rounded-lg border border-stone-300 bg-white px-4 py-3">
        <p class="font-medium whitespace-pre-wrap">{i + 1}. {attempt.questions[i]!.prompt.replaceAll(blank, '…')}</p>
        <p class="mt-1 text-sm {points === 100 ? 'text-stone-700' : 'text-red-700'}">
          {points === 100 ? t('quiz_correct') : points === 0 ? t('quiz_wrong') : t('quiz_partly', { points })}
        </p>
        {#if points < 100}<p class="mt-1 text-sm text-stone-700">{t('quiz_solution', { answer: solution(i) })}</p>{/if}
      </li>
    {/each}
  </ol>
{/if}
