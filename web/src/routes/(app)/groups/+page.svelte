<script lang="ts">
  import { goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let creating = $state(false);
  let name = $state('');
  const action = new Action();

  function submit(event: SubmitEvent) {
    event.preventDefault();
    action.run(async () => {
      const { id } = await api<{ id: number }>('POST', '/api/groups', { name });
      await goto(`/groups/${id}`);
    });
  }
</script>

<svelte:head><title>{t('groups')} · {brand.name}</title></svelte:head>

<div class="flex items-center justify-between gap-4">
  <h1 class="text-2xl font-semibold">{t('groups')}</h1>
  <button class="button" onclick={() => (creating = true)}>{t('new_group')}</button>
</div>

{#if creating}
  <Dialog title={t('new_group')} onclose={() => (creating = false)}>
    <form class="mt-5 space-y-4" onsubmit={submit}>
      <label class="block">{t('group_name')}<input class="field" maxlength="200" required bind:value={name} /></label>
      {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
      <div class="flex justify-end gap-3">
        <button type="button" class="button-plain" onclick={() => (creating = false)}>{t('cancel')}</button>
        <button class="button" disabled={action.busy}>{t('create')}</button>
      </div>
    </form>
  </Dialog>
{/if}

<ul class="mt-6 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
  {#each data.groups as group (group.id)}
    <li class="flex items-center justify-between gap-4 px-4 py-3">
      <a class="font-medium text-brand-dark underline underline-offset-2" href="/groups/{group.id}">{group.name}</a>
      <span class="text-sm text-stone-600">{t('members_count', { count: group.members })}</span>
    </li>
  {:else}
    <li class="px-4 py-10 text-center">
      <p class="font-medium">{t('no_groups')}</p>
      <p class="mt-1 text-stone-600">{t('no_groups_hint')}</p>
    </li>
  {/each}
</ul>
