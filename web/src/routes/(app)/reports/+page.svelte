<script lang="ts">
  import { page } from '$app/state';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import type { MessageKey } from '#lib/messages.ts';
  import Tabs from '#lib/Tabs.svelte';
  import type { PageProps } from './$types';
  import Analytics from './Analytics.svelte';
  import Activity from './Activity.svelte';
  import Progress from './Progress.svelte';
  import Saved from './Saved.svelte';

  let { data }: PageProps = $props();

  const all = [
    ['courses', 'courses'],
    ['paths', 'paths'],
    ['people', 'report_people'],
    ['groups', 'groups'],
    ['saved', 'saved_reports'],
    ['analytics', 'analytics'],
    ['activity', 'activity'],
  ] as const satisfies [string, MessageKey][];
  // Instructors see only their own courses and learning paths.
  let tabs = $derived(data.everyone ? all : all.filter(([name]) => ['courses', 'paths', 'saved'].includes(name)));
  let tab = $derived((tabs.find(([name]) => name === page.url.searchParams.get('tab')) ?? all[0])[0]);
</script>

<svelte:head><title>{t('reports')} · {brand.name}</title></svelte:head>

<h1 class="text-2xl font-semibold">{t('reports')}</h1>
<Tabs label={t('reports')} tabs={tabs.map(([name, label]) => ({ href: `?tab=${name}`, label: t(label), current: tab === name }))} />

{#if tab === 'analytics'}
  <Analytics />
{:else if tab === 'activity'}
  <Activity />
{:else if tab === 'saved'}
  <Saved everyone={data.everyone} />
{:else}
  {#key tab}<Progress by={tab} />{/key}
{/if}
