<script lang="ts">
  import { goto, invalidateAll } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Meeting } from '#lib/api.ts';
  import Back from '#lib/Back.svelte';
  import CertificateLink from '#lib/CertificateLink.svelte';
  import { formatDate, formatTime, t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import LessonEmbed from '#lib/LessonEmbed.svelte';
  import Tutor from '#lib/Tutor.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import Discussion from '#lib/Discussion.svelte';
  import CmiPlayer from '#lib/CmiPlayer.svelte';
  import ScormPlayer from '#lib/ScormPlayer.svelte';
  import LessonFile from '#lib/LessonFile.svelte';
  import ProgressBar from '#lib/ProgressBar.svelte';
  import type { PageProps } from './$types';
  import Assignment from './Assignment.svelte';
  import Quiz from './Quiz.svelte';
  import Survey from './Survey.svelte';

  let { data }: PageProps = $props();

  let course = $derived(data.course);
  let sessions = $state<Meeting[]>([]);
  $effect(() => {
    const id = course.id;
    let stale = false;
    void api<{ meetings: Meeting[] }>('GET', '/api/my/meetings').then(({ meetings }) => {
      if (!stale) sessions = meetings.filter((m) => m.course_id === id);
    }).catch(() => {});
    return () => { stale = true; };
  });
  let lesson = $derived(data.lesson);
  let index = $derived(course.lessons.findIndex((l) => l.id === lesson.id));
  let done = $derived(!!course.lessons[index]?.done);
  let next = $derived(course.lessons[index + 1]);
  let completed = $derived(course.lessons.filter((l) => l.done).length);

  /** The lesson whose recording has been played to the end. */
  let talking = $state(false);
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

{#snippet mark(done: boolean)}
  <span
    aria-hidden="true"
    class="mt-px flex size-5 shrink-0 items-center justify-center rounded-full {done ? 'bg-amber-400 text-pine-900' : 'border-2 border-stone-400'}"
    >{#if done}<Icon name="check" size="size-3" weight={3} />{/if}</span
  >
{/snippet}

{#snippet lessonList()}
  <ol class="space-y-0.5">
    {#each course.lessons as l, i (l.id)}
      {#if l.chapter_title !== course.lessons[i - 1]?.chapter_title}
        <li class="px-3 pt-4 pb-1 text-sm font-semibold text-stone-600">{l.chapter_title}</li>
      {/if}
      <li>
        {#if l.locked}
          <span class="flex items-start gap-2.5 px-3 py-2 text-stone-600">
            {@render mark(false)}{l.title}<span class="sr-only">({t('lesson_locked')})</span>
          </span>
        {:else}
          <a
            href="/learn/{course.id}/{l.id}"
            aria-current={l.id === lesson.id ? 'page' : undefined}
            class="flex items-start gap-2.5 rounded-xl px-3 py-2 {l.id === lesson.id ? 'bg-amber-50 font-semibold' : 'hover:bg-stone-100'}"
          >
            {@render mark(l.done)}{l.title}
            {#if l.done}<span class="sr-only">({t('lesson_done')})</span>{/if}
          </a>
        {/if}
      </li>
    {/each}
  </ol>
{/snippet}

<!-- On larger screens the sidebar has this link. -->
<div class="md:hidden"><Back href="/" label={t('my_learning')} /></div>
<div class="grid items-start gap-6 xl:grid-cols-[19rem_minmax(0,1fr)]">
  <aside class="card p-5">
    <p class="text-lg font-bold">{course.title}</p>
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
    {#if sessions.length}
      <details class="mt-4" open>
        <summary class="cursor-pointer font-semibold">{t('live_sessions')}</summary>
        {#each sessions as m (m.id)}
          <div class="mt-2 text-sm">
            <a class="link" href={m.join_url} target="_blank" rel="noreferrer">{m.title}</a>
            <p>{formatTime(m.starts_at)} · {m.minutes} min</p>
            {#if m.attended}<p class="flex items-center gap-1 font-semibold text-brand-dark"><Icon name="check" size="size-3.5" weight={2.6} />{t('attendance_present')}</p>{/if}
          </div>
        {/each}
      </details>
    {/if}
    <nav class="-mx-2 hidden xl:block" aria-label={t('lessons')}>{@render lessonList()}</nav>
    <details class="mt-3 border-t border-stone-200 pt-3 xl:hidden">
      <summary class="cursor-pointer font-semibold">{t('lessons')}</summary>
      <div class="-mx-2">{@render lessonList()}</div>
    </details>
  </aside>

  <article class="card min-w-0 px-5 py-6 md:p-8">
    {#if course.completed_at}
      <p class="mb-6 rounded-xl bg-brand-soft p-3 text-brand-dark" role="status">
        {t('course_done')}
        {#if course.certificate}<CertificateLink code={course.certificate} of={course.title} />{/if}
      </p>
    {:else if course.renew_before}
      <p class="mb-6 rounded-xl bg-brand-soft p-3 text-brand-dark">
        {t(new Date(course.renew_before) < new Date() ? 'renew_expired' : 'renew_soon', { date: formatDate(course.renew_before) })}
      </p>
    {/if}
    <h1 class="page-title">{lesson.title}</h1>
    <!-- The server has removed everything unsafe from this text. -->
    {#if lesson.body}<div id="lesson-text" class="prose mt-5 max-w-prose">{@html lesson.body}</div>{/if}
    {#key lesson.id}
      <div class="mt-5">
        {#if lesson.kind === 'lti'}
          <a class="button" href={path + '/lti'} target="_blank" rel="noreferrer">{t('launch_tool')}</a>
        {:else if lesson.kind === 'cmi5'}
          <CmiPlayer {path} {done} />
        {:else if lesson.kind === 'scorm'}
          <ScormPlayer {path} title={lesson.title} {done} />
        {:else if lesson.file}
          <LessonFile file={lesson.file} subtitles={lesson.subtitles ?? []} onended={() => (played = lesson.id)} />
        {/if}
        {#if lesson.kind === 'embed' && lesson.url}<LessonEmbed url={lesson.url} title={lesson.title} />{/if}
        {#if lesson.quiz}<Quiz {path} quiz={lesson.quiz} />{/if}
        {#if lesson.survey}<Survey {path} survey={lesson.survey} {done} onsent={proceed} />{/if}
        {#if lesson.assignment}<Assignment {path} assignment={lesson.assignment} />{/if}
      </div>
    {/key}
    <!-- Surveys and assignments have their own buttons. -->
    <div class="mt-8 border-t border-stone-200 pt-5" hidden={(!!lesson.survey || !!lesson.assignment || lesson.kind === 'scorm' || lesson.kind === 'cmi5') && !settled}>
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
        <a class="button-plain" href="/">{t('my_courses')}</a>
      {/if}
    </div>
    {#if brand.ai && lesson.body}
      {#key lesson.id}<Tutor {path} course={course.id} />{/key}
    {/if}
    <details bind:open={talking} class="mt-6 border-t border-stone-200 pt-4">
      <summary class="mb-4 cursor-pointer font-semibold">{t('discussion')}</summary>
      {#if talking}{#key course.id + '-' + !!course.completed_at}<Discussion id={course.id} />{/key}{/if}
    </details>
  </article>
</div>
