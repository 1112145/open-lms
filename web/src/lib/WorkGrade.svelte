<script lang="ts">
  import type { Work } from './api.ts';
  import { formatTime, t } from './i18n.svelte.ts';

  let { work }: { work: Work } = $props();
</script>

{#if work.score !== null}
  <div class="rounded-md p-4 {work.passed ? 'bg-brand-soft text-brand-dark' : 'bg-amber-100 text-amber-950'}">
    <p class="text-lg font-semibold">{t(work.passed ? 'quiz_passed' : 'quiz_failed', { score: work.score })}</p>
    {#if work.feedback}<p class="mt-2 whitespace-pre-wrap wrap-anywhere">{work.feedback}</p>{/if}
    <p class="mt-2 text-sm">{t('work_graded_by', { name: work.graded_by, time: formatTime(work.graded_at!) })}</p>
  </div>
{/if}
