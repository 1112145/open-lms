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

<ul class="card mt-6 divide-y divide-stone-200">
  {#each data.paths as path (path.id)}
    <li class="flex flex-wrap items-center gap-x-4 gap-y-1 px-5 py-4 md:px-6">
      <div class="min-w-0 grow">
        <a class="font-semibold underline-offset-2 hover:underline" href="/paths/{path.id}">{path.name}</a>
        <p class="text-sm text-stone-600 first-letter:uppercase">{t('course_by', { name: path.owner_name })}</p>
      </div>
      <span class="text-sm text-stone-600">{t('courses_count', { count: path.courses })}</span>
    </li>
  {:else}
    <li class="px-4 py-10 text-center">
      <p class="font-semibold">{t('no_paths')}</p>
      <p class="mt-1 text-stone-600">{t('no_paths_hint')}</p>
    </li>
  {/each}
</ul>
