<script lang="ts">
  import type { MyCourseItem, MyPath } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { calendarEntries } from '#lib/calendar.ts';
  import CertificateLink from '#lib/CertificateLink.svelte';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import { waitsForGrade } from '#lib/progress.ts';
  import ProgressBar from '#lib/ProgressBar.svelte';
  import Ridge from '#lib/Ridge.svelte';
  import type { PageProps } from './$types';
  import Current from './Current.svelte';
  import CurrentCourse from './CurrentCourse.svelte';
  import Head from './Head.svelte';
  import Profile from './Profile.svelte';
  import Week from './Week.svelte';

  let { data }: PageProps = $props();

  let mine = $derived(new Map(data.courses.map((c) => [c.id, c])));
  let paths = $derived(data.paths.filter((p) => !p.completed_at));
  let completed = $derived(data.paths.filter((p) => p.completed_at));
  // Courses of a path that is not completed are listed there.
  let others = $derived(data.courses.filter((c) => c.id !== data.current?.course.id && !paths.some((p) => p.course_ids.includes(c.id))));

  let news = $derived(data.announcements);
  const now = new Date();
  const soonDays = 7;
  let soon = $derived(
    data.courses.filter((c) => {
      const days = c.due_at ? (new Date(c.due_at).getTime() - now.getTime()) / 864e5 : -1;
      return !c.completed_at && !c.handed_in && days >= 0 && days <= soonDays;
    }),
  );

  /** Names what a course waits for, without what has to come before those. */
  function opensAfter({ waits_for }: MyCourseItem): string {
    const earlier = new Set(waits_for.flatMap((w) => mine.get(w.id)!.waits_for.map((c) => c.id)));
    return waits_for
      .filter((w) => !earlier.has(w.id))
      .map((w) => w.title)
      .join(', ');
  }
</script>

<svelte:head><title>{t('my_courses')} · {brand.name}</title></svelte:head>

{#snippet due(of: MyCourseItem | MyPath, handedIn: boolean)}
  {#if handedIn}
    <span class="text-sm text-stone-600">{t('handed_in')}</span>
  {:else if of.due_at}
    {const overdue = $derived(new Date(of.due_at) < new Date())}
    <span class="text-sm {overdue ? 'font-semibold text-red-700' : 'text-stone-600'}">
      {t(overdue ? 'overdue' : 'renew_before' in of && of.renew_before ? 'renew_by' : 'due', { date: formatDate(of.due_at) })}
    </span>
  {/if}
{/snippet}

{#snippet open(course: MyCourseItem)}
  {const text = $derived(t(course.completed_at ? 'review' : course.lessons_done || course.handed_in ? 'continue_course' : 'start'))}
  <a class="shrink-0 {course.completed_at ? 'button-plain' : 'button'}" href="/learn/{course.id}" aria-label="{text}: {course.title}">{text}</a>
{/snippet}

{#snippet done(course: MyCourseItem)}
  {#if course.certificate}
    <CertificateLink code={course.certificate} of={course.title} />
  {:else}
    <span class="text-sm font-semibold text-brand-dark">{t('my_courses_done')}</span>
  {/if}
{/snippet}

<Head {news} course={!!data.current} />
{#if data.current}
  <CurrentCourse {...data.current} />
{:else if data.courses.length === 0}
  <div class="card mt-6 px-6 py-14 text-center">
    <p class="text-lg font-bold">{t('no_courses')}</p>
    <p class="mt-1 text-stone-600">{t('no_courses_hint')}</p>
  </div>
{/if}

<div class="mt-6 grid gap-6 lg:grid-cols-2">
  <Week entries={calendarEntries(data, now)} {now} />
  <Current bind:news {soon} />
</div>

{#each paths as path (path.id)}
  {const courses = $derived(path.course_ids.map((id) => mine.get(id)!))}
  {const finished = $derived(courses.filter((c) => c.completed_at).length)}
  <section class="panel mt-6" aria-labelledby="path-{path.id}">
    <div class="flex flex-wrap items-baseline justify-between gap-x-6">
      <h2 id="path-{path.id}" class="text-lg font-bold">{path.name}</h2>
      {@render due(path, waitsForGrade(path, courses))}
    </div>
    <p class="mt-1 max-w-prose whitespace-pre-line text-stone-700">{path.description}</p>
    <div class="mt-3">
      <ProgressBar value={finished} max={courses.length} label={t('progress_courses', { done: finished, total: courses.length })} />
    </div>
    <ol class="mt-3 divide-y divide-stone-200">
      {#each courses as course, i (course.id)}
        <li class="flex items-center gap-4 py-3 last:pb-0">
          <span
            aria-hidden="true"
            class="flex size-[30px] shrink-0 items-center justify-center rounded-full text-sm font-semibold {course.completed_at
              ? 'bg-amber-400 text-pine-900'
              : 'border-2 border-stone-300 text-stone-600'}"
            >{#if course.completed_at}<Icon name="check" weight={2.6} />{:else if path.ordered}{i + 1}{/if}</span
          >
          <div class="min-w-0 grow">
            <h3 class="font-semibold">{course.title}</h3>
            <p class="flex flex-wrap gap-x-4 text-sm text-stone-600">
              {#if course.completed_at}
                {@render done(course)}
              {:else if course.waits_for.length}
                {t('opens_after')} {opensAfter(course)}
              {:else}
                <span>{t('progress_of', { done: course.lessons_done, total: course.lesson_count })}</span>
                {#if course.handed_in || course.due_at !== path.due_at}{@render due(course, course.handed_in)}{/if}
              {/if}
            </p>
          </div>
          {#if !course.waits_for.length}{@render open(course)}{/if}
        </li>
      {/each}
    </ol>
  </section>
{/each}

{#if others.length}
  {#if others.length < data.courses.length}<h2 class="mt-10 text-xl font-bold">{t('other_courses')}</h2>{/if}
  <ul class="mt-6 grid grid-cols-[repeat(auto-fill,minmax(min(18rem,100%),1fr))] gap-6">
    {#each others as course (course.id)}
      <li class="card flex flex-col overflow-hidden">
        <Ridge id={course.id} />
        <div class="flex grow flex-col p-5">
          <h2 class="text-lg font-bold wrap-anywhere">{course.title}</h2>
          {#if course.category}<p class="mt-0.5 text-sm text-stone-600">{course.category}</p>{/if}
          <p class="mt-1.5 line-clamp-3 text-stone-700">{course.description}</p>
          <div class="mt-auto pt-4">
            <ProgressBar
              value={course.lessons_done}
              max={course.lesson_count}
              label={t('progress_of', { done: course.lessons_done, total: course.lesson_count })}
            />
            <div class="mt-3 flex min-h-12 flex-wrap items-center justify-between gap-3">
              {#if course.waits_for.length}
                <p class="text-sm text-stone-600">{t('opens_after')} {opensAfter(course)}</p>
              {:else}
                {@render open(course)}
                {#if course.completed_at}{@render done(course)}{:else}{@render due(course, course.handed_in)}{/if}
              {/if}
            </div>
          </div>
        </div>
      </li>
    {/each}
  </ul>
{/if}

<Profile />

{#if completed.length}
  <h2 class="mt-10 text-xl font-bold">{t('completed_paths')}</h2>
  <ul class="card mt-4 divide-y divide-stone-200">
    {#each completed as path (path.id)}
      <li class="flex flex-wrap justify-between gap-x-6 px-5 py-3.5">
        <span class="font-semibold">{path.name}</span>
        <span class="text-sm text-stone-600">{t('my_courses_done')}: {formatDate(path.completed_at!)}</span>
      </li>
    {/each}
  </ul>
{/if}
