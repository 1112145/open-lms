<script lang="ts">
  import { page } from '$app/state';
  import type { PathLearner } from '#lib/api.ts';
  import Back from '#lib/Back.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import LearnerList from '#lib/LearnerList.svelte';
  import Tabs from '#lib/Tabs.svelte';
  import type { PageProps } from './$types';
  import Details from './Details.svelte';

  let { data }: PageProps = $props();

  let path = $derived(data.path);
  const tabs = ['details', 'learners'] as const;
  let tab = $derived(tabs.find((name) => name === page.url.searchParams.get('tab')) ?? 'details');

  const progress = ({ courses_done, courses }: PathLearner) => ({
    value: courses_done,
    max: courses,
    label: t('progress_courses', { done: courses_done, total: courses }),
  });
</script>

<svelte:head><title>{path.name} · {brand.name}</title></svelte:head>

<Back href="/paths" label={t('paths')} />
<h1 class="page-title">{path.name}</h1>
<div class="mt-6"><Tabs label={path.name} tabs={tabs.map((name) => ({ href: `?tab=${name}`, label: t(name), current: tab === name }))} /></div>

<div class="mt-6">
  {#if tab === 'details'}
    <Details {path} onchange={(p) => (path = p)} />
  {:else if path.courses.length}
    <LearnerList
      path="/api/paths/{path.id}"
      texts={{ assign: t('assign_path'), empty: t('path_no_learners') }}
      days={path.due_days}
      {progress}
    />
  {:else}
    <p class="text-stone-700">{t('path_courses_first')}</p>
  {/if}
</div>
