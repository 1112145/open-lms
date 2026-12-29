<script lang="ts">
  import { page } from '$app/state';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Course, type LessonKind } from '#lib/api.ts';
  import Back from '#lib/Back.svelte';
  import Authoring from '#lib/Authoring.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Ridge from '#lib/Ridge.svelte';
  import Tabs from '#lib/Tabs.svelte';
  import type { PageProps } from './$types';
  import Discussion from '#lib/Discussion.svelte';
  import Meetings from './Meetings.svelte';
  import Skills from './Skills.svelte';
  import Details from './Details.svelte';
  import Learners from './Learners.svelte';
  import Outline from './Outline.svelte';
  import Submissions from './Submissions.svelte';
  import Surveys from './Surveys.svelte';

  let { data }: PageProps = $props();

  let course = $derived(data.course);
  const has = (kind: LessonKind) => course.chapters.some((c) => c.lessons.some((l) => l.kind === kind));
  let tabs = $derived([
    'content',
    'details',
    'learners',
    'skills',
    ...(course.published_at ? (['live_sessions', 'discussion'] as const) : []),
    // Learners can still hand in work for a lesson that is only gone from the draft.
    ...(has('assignment') || course.waiting ? (['submissions'] as const) : []),
    ...(has('survey') ? (['survey_results'] as const) : []),
  ] as const);
  let tab = $derived(tabs.find((name) => name === page.url.searchParams.get('tab')) ?? 'content');
  let graded = $derived(page.url.searchParams.has('graded'));
  const label = (name: (typeof tabs)[number]) => t(name) + (name === 'submissions' && course.waiting ? ` (${course.waiting})` : '');
  const action = new Action();

  const publish = () =>
    action.run(async () => {
      course = await api<Course>('POST', `/api/courses/${course.id}/publish`);
    });
</script>

<svelte:head><title>{course.title} · {brand.name}</title></svelte:head>

<Back href="/courses" label={t('courses')} />
<section class="grid overflow-hidden rounded-[20px] bg-pine-600 text-white md:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
  <div class="px-5 py-7 md:px-8">
    <h1 class="text-[1.75rem] leading-tight font-bold tracking-[-0.025em] wrap-anywhere md:text-[2.125rem]">{course.title}</h1>
    <p class="mt-1.5 text-pine-50 first-letter:uppercase">{[course.category, t('course_by', { name: course.owner_name })].filter(Boolean).join(', ')}</p>
    <div class="mt-4 flex flex-wrap items-center gap-x-4 gap-y-3">
      <span class="pill {course.published_at && !course.changed ? 'bg-pine-50 text-pine-700' : course.published_at ? 'bg-amber-200 text-amber-900' : 'bg-stone-200 text-stone-700'}">
        {t(!course.published_at ? 'draft' : course.changed ? 'unpublished_changes' : 'published')}
      </span>
      {#if course.needs_review}
        <button class="button button-sun" disabled={action.busy} onclick={() => action.run(async () => {
          await api('POST', '/api/courses/' + course.id + '/review');
          course = { ...course, needs_review: false };
        })}>{t('review_draft')}</button>
      {:else if course.changed}
        <button class="button button-sun" disabled={action.busy} onclick={publish}>
          {t(course.published_at ? 'publish_changes' : 'publish')}
        </button>
      {/if}
    </div>
  </div>
  <Ridge size="hidden h-full min-h-35 md:block" />
</section>
{#if action.error}<p class="mt-3 text-red-700" role="alert">{action.error}</p>{/if}

{#if course.translations.length}
  <p class="mt-3">{t('linked_courses')}
    {#each course.translations as linked (linked.id)}<a class="link ml-3" href="/courses/{linked.id}">{linked.title}</a>{/each}
  </p>
{/if}
<div class="mt-6"><Tabs label={course.title} tabs={tabs.map((name) => ({ href: `?tab=${name}`, label: label(name), current: tab === name }))} /></div>

<div class="mt-6">
  {#if tab === 'learners'}
    <Learners {course} />
  {:else if tab === 'submissions'}
    {#key graded}<Submissions courseId={course.id} {graded} />{/key}
  {:else if tab === 'survey_results'}
    <Surveys courseId={course.id} />
  {:else if tab === 'live_sessions'}
    <Meetings id={course.id} />
  {:else if tab === 'skills'}
    <Skills id={course.id} />
  {:else if tab === 'discussion'}
    <div class="panel max-w-3xl"><Discussion id={course.id} /></div>
  {:else if tab === 'details'}
    {#if brand.ai}<Authoring source={course.id} />{/if}
    <Details {course} onchange={(c) => (course = c)} />
  {:else}
    <Outline {course} onchange={(c) => (course = c)} />
  {/if}
</div>
