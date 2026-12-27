<script lang="ts">
  import type { Course, Learner } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import LearnerList from '#lib/LearnerList.svelte';
  import Attempts from './Attempts.svelte';

  let { course }: { course: Course } = $props();

  /** The learner whose quiz results are open. */
  let results = $state<Learner>();
  let hasQuiz = $derived(course.chapters.some((c) => c.lessons.some((l) => l.kind === 'quiz')));

  const progress = ({ lessons_done }: Learner, lessons: number) => ({
    value: lessons_done,
    max: lessons,
    label: t('progress_of', { done: lessons_done, total: lessons }),
  });
</script>

{#if course.published_at}
  <!-- Until the course is published, its new number of days does not count. -->
  <LearnerList
    path="/api/courses/{course.id}"
    texts={{ assign: t('assign'), empty: t('no_learners') }}
    days={course.changed ? null : course.due_days}
    {progress}
  >
    {#snippet extra(l)}
      {#if hasQuiz}
        <button class="link" aria-label="{t('quiz_results')}: {l.name}" onclick={() => (results = l)}>{t('quiz_results')}</button>
      {/if}
    {/snippet}
  </LearnerList>
{:else}
  <p class="text-stone-700">{t('publish_first')}</p>
{/if}

{#if results}<Attempts courseId={course.id} learner={results} onclose={() => (results = undefined)} />{/if}
