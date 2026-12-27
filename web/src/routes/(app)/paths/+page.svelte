<script lang="ts">
  import { goto } from '$app/navigation';
  import { api } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import CreateDialog from '#lib/CreateDialog.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import Head from '../courses/Head.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let creating = $state(false);

  async function create(name: string) {
    const { id } = await api<{ id: number }>('POST', '/api/paths', { name });
    await goto(`/paths/${id}`);
  }
</script>

<svelte:head><title>{t('paths')} · {brand.name}</title></svelte:head>

<Head create={t('new_path')} oncreate={() => (creating = true)} />
{#if creating}
  <CreateDialog title={t('new_path')} label={t('path_name')} {create} onclose={() => (creating = false)} />
{/if}

<ul class="mt-6 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
  {#each data.paths as path (path.id)}
    <li class="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3">
      <div class="min-w-0 grow">
        <a class="link" href="/paths/{path.id}">{path.name}</a>
        <p class="text-sm text-stone-600">{path.owner_name}</p>
      </div>
      <span class="text-sm text-stone-600">{t('courses_count', { count: path.courses })}</span>
    </li>
  {:else}
    <li class="px-4 py-10 text-center">
      <p class="font-medium">{t('no_paths')}</p>
      <p class="mt-1 text-stone-600">{t('no_paths_hint')}</p>
    </li>
  {/each}
</ul>
