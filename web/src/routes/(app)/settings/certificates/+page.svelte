<script lang="ts">
  import { goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let creating = $state(false);
  let name = $state('');
  const action = new Action();

  function submit(event: SubmitEvent) {
    event.preventDefault();
    action.run(async () => {
      const { id } = await api<{ id: number }>('POST', '/api/certificate-templates', { name });
      await goto(`/settings/certificates/${id}`);
    });
  }
</script>

<svelte:head><title>{t('certificates')} · {brand.name}</title></svelte:head>

<div class="mt-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
  <p class="max-w-prose text-stone-600">{t('templates_hint')}</p>
  <button class="button" onclick={() => (creating = true)}>{t('new_template')}</button>
</div>

{#if creating}
  <Dialog title={t('new_template')} onclose={() => (creating = false)}>
    <form class="mt-5 space-y-4" onsubmit={submit}>
      <label class="block">{t('template_name')}<input class="field" maxlength="200" required bind:value={name} /></label>
      {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
      <div class="flex justify-end gap-3">
        <button type="button" class="button-plain" onclick={() => (creating = false)}>{t('cancel')}</button>
        <button class="button" disabled={action.busy}>{t('create')}</button>
      </div>
    </form>
  </Dialog>
{/if}

<ul class="mt-6 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
  {#each data.templates as template (template.id)}
    <li class="px-4 py-3"><a class="link" href="/settings/certificates/{template.id}">{template.name}</a></li>
  {:else}
    <li class="px-4 py-10 text-center text-stone-600">{t('no_templates')}</li>
  {/each}
</ul>
