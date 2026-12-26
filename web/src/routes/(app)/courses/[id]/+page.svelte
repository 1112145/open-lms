<script lang="ts">
  import { page } from '$app/state';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Course } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';
  import Details from './Details.svelte';
  import Learners from './Learners.svelte';
  import Outline from './Outline.svelte';

  let { data }: PageProps = $props();

  let course = $derived(data.course);
  let tab = $derived(page.url.searchParams.get('tab') ?? 'content');
  const action = new Action();

  const publish = () =>
    action.run(async () => {
      course = await api<Course>('POST', `/api/courses/${course.id}/publish`);
    });
</script>

<svelte:head><title>{course.title} · {brand.name}</title></svelte:head>

<p><a class="link" href="/courses">← {t('courses')}</a></p>
<div class="mt-2 flex flex-wrap items-center gap-x-4 gap-y-3">
  <h1 class="min-w-0 text-2xl font-semibold">{course.title}</h1>
  <span class="text-sm text-stone-600">
    {t(!course.published_at ? 'draft' : course.changed ? 'unpublished_changes' : 'published')}
  </span>
  {#if course.changed}
    <button class="button sm:ml-auto" disabled={action.busy} onclick={publish}>
      {t(course.published_at ? 'publish_changes' : 'publish')}
    </button>
  {/if}
</div>
{#if action.error}<p class="mt-3 text-red-700" role="alert">{action.error}</p>{/if}

<nav class="mt-6 flex gap-6 border-b border-stone-300">
  {#each ['content', 'details', 'learners'] as const as name (name)}
    <a
      href="?tab={name}"
      aria-current={tab === name ? 'page' : undefined}
      class="-mb-px border-b-2 py-2 {tab === name ? 'border-brand font-semibold' : 'border-transparent text-stone-700'}"
      >{t(name)}</a
    >
  {/each}
</nav>

<div class="mt-6">
  {#if tab === 'learners'}
    <Learners {course} />
  {:else if tab === 'details'}
    <Details {course} onchange={(c) => (course = c)} />
  {:else}
    <Outline {course} onchange={(c) => (course = c)} />
  {/if}
</div>
