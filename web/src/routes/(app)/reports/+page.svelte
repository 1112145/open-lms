<script lang="ts">
  import { page } from '$app/state';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import type { MessageKey } from '#lib/messages.ts';
  import type { PageProps } from './$types';
  import Activity from './Activity.svelte';
  import Progress from './Progress.svelte';

  let { data }: PageProps = $props();

  const all = [
    ['courses', 'courses'],
    ['people', 'report_people'],
    ['groups', 'groups'],
    ['activity', 'activity'],
  ] as const satisfies [string, MessageKey][];
  // Instructors see only their own courses.
  let tabs = $derived(data.everyone ? all : all.slice(0, 1));
  let tab = $derived((tabs.find(([name]) => name === page.url.searchParams.get('tab')) ?? all[0])[0]);
</script>

<svelte:head><title>{t('reports')} · {brand.name}</title></svelte:head>

<h1 class="text-2xl font-semibold">{t('reports')}</h1>
{#if tabs.length > 1}
  <nav class="mt-4 flex flex-wrap gap-x-6 border-b border-stone-300" aria-label={t('reports')}>
    {#each tabs as [name, label] (name)}
      <a
        href="?tab={name}"
        aria-current={tab === name ? 'page' : undefined}
        class="-mb-px border-b-2 py-2 {tab === name ? 'border-brand font-semibold' : 'border-transparent text-stone-700'}">{t(label)}</a
      >
    {/each}
  </nav>
{/if}

{#if tab === 'activity'}
  <Activity />
{:else}
  {#key tab}<Progress by={tab} />{/key}
{/if}
