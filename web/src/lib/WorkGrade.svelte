<script lang="ts">
  import type { Work } from './api.ts';
  import { formatTime, t } from './i18n.svelte.ts';

  let { work }: { work: Work } = $props();
</script>

{#if work.score !== null}
  <div class="rounded-xl p-4 {work.passed ? 'bg-brand-soft text-brand-dark' : 'bg-amber-200 text-amber-900'}">
    <p class="text-lg font-bold">{t(work.passed ? 'quiz_passed' : 'quiz_failed', { score: work.score })}</p>
    {#if work.feedback}<p class="mt-2 whitespace-pre-wrap wrap-anywhere">{work.feedback}</p>{/if}
    <p class="mt-2 text-sm">{t('work_graded_by', { name: work.graded_by, time: formatTime(work.graded_at!) })}</p>
  </div>
{/if}
