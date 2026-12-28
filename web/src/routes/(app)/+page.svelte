<script lang="ts">
  import type { MyCourseItem, MyPath } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import CertificateLink from '#lib/CertificateLink.svelte';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import { waitsForGrade } from '#lib/progress.ts';
  import ProgressBar from '#lib/ProgressBar.svelte';
  import type { PageProps } from './$types';
  import Current from './Current.svelte';
  import Profile from './Profile.svelte';
  import Head from './Head.svelte';

  let { data }: PageProps = $props();

  let mine = $derived(new Map(data.courses.map((c) => [c.id, c])));
  let paths = $derived(data.paths.filter((p) => !p.completed_at));
  let completed = $derived(data.paths.filter((p) => p.completed_at));
  // Courses of a path that is not completed are listed there.
  let others = $derived(data.courses.filter((c) => !paths.some((p) => p.course_ids.includes(c.id))));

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
    <span class="text-sm {overdue ? 'font-medium text-red-700' : 'text-stone-600'}">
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
    <span class="text-sm font-medium text-brand-dark">{t('my_courses_done')}</span>
  {/if}
{/snippet}

<Head />
<Profile />
<Current announcements={data.announcements} />
{#if data.courses.length === 0}
  <div class="mt-6 rounded-lg border border-dashed border-stone-400 px-6 py-14 text-center">
    <p class="font-medium">{t('no_courses')}</p>
    <p class="mt-1 text-stone-600">{t('no_courses_hint')}</p>
  </div>
{/if}

{#each paths as path (path.id)}
  {const courses = $derived(path.course_ids.map((id) => mine.get(id)!))}
  {const finished = $derived(courses.filter((c) => c.completed_at).length)}
  <section class="mt-6 rounded-lg border border-stone-300 bg-white p-5" aria-labelledby="path-{path.id}">
    <div class="flex flex-wrap items-baseline justify-between gap-x-6">
      <h2 id="path-{path.id}" class="text-lg font-semibold">{path.name}</h2>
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
            class="flex size-7 shrink-0 items-center justify-center rounded-full text-sm {course.completed_at
              ? 'bg-brand text-white'
              : 'border border-stone-400 text-stone-600'}">{course.completed_at ? '✓' : path.ordered ? i + 1 : ''}</span
          >
          <div class="min-w-0 grow">
            <h3 class="font-medium">{course.title}</h3>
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

{#if paths.length && others.length}<h2 class="mt-10 text-xl font-semibold">{t('other_courses')}</h2>{/if}
<ul class="mt-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
  {#each others as course (course.id)}
    <li class="flex flex-col rounded-lg border border-stone-300 bg-white p-5">
      {#if course.category}<p class="text-sm text-stone-600">{course.category}</p>{/if}
      <h2 class="text-lg font-semibold">{course.title}</h2>
      <p class="mt-1 line-clamp-3 text-stone-700">{course.description}</p>
      <div class="mt-auto pt-4">
        <ProgressBar
          value={course.lessons_done}
          max={course.lesson_count}
          label={t('progress_of', { done: course.lessons_done, total: course.lesson_count })}
        />
        <div class="mt-3 flex min-h-10 items-center justify-between gap-3">
          {#if course.waits_for.length}
            <p class="text-sm text-stone-600">{t('opens_after')} {opensAfter(course)}</p>
          {:else}
            {@render open(course)}
            {#if course.completed_at}{@render done(course)}{:else}{@render due(course, course.handed_in)}{/if}
          {/if}
        </div>
      </div>
    </li>
  {/each}
</ul>

{#if completed.length}
  <h2 class="mt-10 text-xl font-semibold">{t('completed_paths')}</h2>
  <ul class="mt-4 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
    {#each completed as path (path.id)}
      <li class="flex flex-wrap justify-between gap-x-6 px-4 py-3">
        <span class="font-medium">{path.name}</span>
        <span class="text-sm text-stone-600">{t('my_courses_done')}: {formatDate(path.completed_at!)}</span>
      </li>
    {/each}
  </ul>
{/if}
