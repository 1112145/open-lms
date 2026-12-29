<script lang="ts">
  import { goto } from '$app/navigation';
  import { api } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import CreateDialog from '#lib/CreateDialog.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let creating = $state(false);

  async function create(name: string) {
    const { id } = await api<{ id: number }>('POST', '/api/certificate-templates', { name });
    await goto(`/settings/certificates/${id}`);
  }
</script>

<svelte:head><title>{t('certificates')} · {brand.name}</title></svelte:head>

<div class="mt-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
  <p class="max-w-prose text-stone-600">{t('templates_hint')}</p>
  <button class="button" onclick={() => (creating = true)}><Icon name="plus" weight={2.2} />{t('new_template')}</button>
</div>

{#if creating}
  <CreateDialog title={t('new_template')} label={t('template_name')} {create} onclose={() => (creating = false)} />
{/if}

<ul class="card mt-6 divide-y divide-stone-200">
  {#each data.templates as template (template.id)}
    <li class="px-5 py-3.5"><a class="link" href="/settings/certificates/{template.id}">{template.name}</a></li>
  {:else}
    <li class="px-4 py-10 text-center text-stone-600">{t('no_templates')}</li>
  {/each}
</ul>
