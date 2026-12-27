<script lang="ts">
  import { goto, invalidateAll } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import CertificateLink from '#lib/CertificateLink.svelte';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import LessonEmbed from '#lib/LessonEmbed.svelte';
  import LessonFile from '#lib/LessonFile.svelte';
  import ProgressBar from '#lib/ProgressBar.svelte';
  import type { PageProps } from './$types';
  import Assignment from './Assignment.svelte';
  import Quiz from './Quiz.svelte';
  import Survey from './Survey.svelte';

  let { data }: PageProps = $props();

  let course = $derived(data.course);
  let lesson = $derived(data.lesson);
  let index = $derived(course.lessons.findIndex((l) => l.id === lesson.id));
  let done = $derived(!!course.lessons[index]?.done);
  let next = $derived(course.lessons[index + 1]);
  let completed = $derived(course.lessons.filter((l) => l.done).length);

  /** The lesson whose recording has been played to the end. */
  let played = $state<number>();
  let blocked = $derived(lesson.must_play && !done && played !== lesson.id);
  let latest = $derived(lesson.assignment?.work[0]);
  /** There is nothing left to do here for now. */
  let settled = $derived(done || (!!latest && !latest.graded_at));
  const action = new Action();

  let path = $derived(`/api/my/courses/${course.id}/lessons/${lesson.id}`);

  /** Goes on after the lesson has been completed. */
  const proceed = () => (next ? goto(`/learn/${course.id}/${next.id}`, { invalidateAll: true }) : invalidateAll());
  const complete = () =>
    action.run(async () => {
      await api('POST', `${path}/complete`);
      await proceed();
    });
</script>

<svelte:head><title>{lesson.title} · {course.title}</title></svelte:head>

{#snippet lessonList()}
  <ol class="space-y-0.5">
    {#each course.lessons as l, i (l.id)}
      {#if l.chapter_title !== course.lessons[i - 1]?.chapter_title}
        <li class="px-3 pt-4 pb-1 text-sm font-semibold text-stone-600">{l.chapter_title}</li>
      {/if}
      <li>
        {#if l.locked}
          <span class="flex gap-2 px-3 py-2 text-stone-500">
            <span aria-hidden="true">○</span>{l.title}<span class="sr-only">({t('lesson_locked')})</span>
          </span>
        {:else}
          <a
            href="/learn/{course.id}/{l.id}"
            aria-current={l.id === lesson.id ? 'page' : undefined}
            class="flex gap-2 rounded-md px-3 py-2 {l.id === lesson.id ? 'bg-brand-soft font-medium' : 'hover:bg-stone-200'}"
          >
            <span aria-hidden="true" class="text-brand-dark">{l.done ? '✓' : '○'}</span>{l.title}
            {#if l.done}<span class="sr-only">({t('lesson_done')})</span>{/if}
          </a>
        {/if}
      </li>
    {/each}
  </ol>
{/snippet}

<div class="grid gap-8 md:grid-cols-[16rem_minmax(0,1fr)]">
  <aside>
    <p class="text-lg font-semibold">{course.title}</p>
    {#if !course.completed_at && (course.handed_in || course.due_at)}
      <p class="mb-2 text-sm text-stone-600">
        {course.handed_in ? t('handed_in') : t('due', { date: formatDate(course.due_at!) })}
      </p>
    {/if}
    <div class="mt-2">
      <ProgressBar
        value={completed}
        max={course.lessons.length}
        label={t('progress_of', { done: completed, total: course.lessons.length })}
      />
    </div>
    <nav class="hidden md:block" aria-label={t('lessons')}>{@render lessonList()}</nav>
    <details class="mt-3 rounded-md border border-stone-300 bg-white md:hidden">
      <summary class="px-3 py-2 font-medium">{t('lessons')}</summary>
      <div class="pb-2">{@render lessonList()}</div>
    </details>
  </aside>

  <article class="min-w-0">
    {#if course.completed_at}
      <p class="mb-6 rounded-md bg-brand-soft p-3 text-brand-dark" role="status">
        {t('course_done')}
        {#if course.certificate}<CertificateLink code={course.certificate} of={course.title} />{/if}
      </p>
    {:else if course.renew_before}
      <p class="mb-6 rounded-md bg-brand-soft p-3 text-brand-dark">
        {t(new Date(course.renew_before) < new Date() ? 'renew_expired' : 'renew_soon', { date: formatDate(course.renew_before) })}
      </p>
    {/if}
    <h1 class="text-2xl font-semibold">{lesson.title}</h1>
    <!-- The server has removed everything unsafe from this text. -->
    {#if lesson.body}<div class="prose mt-5 max-w-prose">{@html lesson.body}</div>{/if}
    {#key lesson.id}
      <div class="mt-5">
        {#if lesson.file}<LessonFile file={lesson.file} onended={() => (played = lesson.id)} />{/if}
        {#if lesson.url}<LessonEmbed url={lesson.url} title={lesson.title} />{/if}
        {#if lesson.quiz}<Quiz {path} quiz={lesson.quiz} />{/if}
        {#if lesson.survey}<Survey {path} survey={lesson.survey} {done} onsent={proceed} />{/if}
        {#if lesson.assignment}<Assignment {path} assignment={lesson.assignment} />{/if}
      </div>
    {/key}
    <!-- Surveys and assignments have their own buttons. -->
    <div class="mt-8 border-t border-stone-300 pt-5" hidden={(!!lesson.survey || !!lesson.assignment) && !settled}>
      {#if blocked}<p id="blocked" class="mb-3 text-stone-700">{t('play_first')}</p>{/if}
      {#if action.error}<p class="mb-3 text-red-700" role="alert">{action.error}</p>{/if}
      {#if !settled && lesson.quiz}
        <p class="text-stone-700">{t('quiz_pass_first')}</p>
      {:else if !settled}
        <button
          class="button"
          disabled={blocked || action.busy}
          aria-describedby={blocked ? 'blocked' : undefined}
          onclick={complete}>{t(next ? 'complete_continue' : 'complete_lesson')}</button
        >
      {:else if next && !next.locked}
        <a class="button" href="/learn/{course.id}/{next.id}">{t('next_lesson')}</a>
      {:else}
        <a class="button-plain inline-block" href="/">{t('my_courses')}</a>
      {/if}
    </div>
  </article>
</div>
