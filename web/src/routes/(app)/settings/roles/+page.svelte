<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  const grants = [
    ['courses.edit', 'own_courses'], ['courses.edit_any', 'all_courses_edit'], ['reports.view', 'all_reports'],
    ['groups.manage', 'manage_groups'], ['announcements.manage', 'manage_communications'],
  ] as const;
  const action = new Action();
  const url = '/api/settings/roles';
  let roles = $state<{ id: number; name: string; permissions: string[] }[]>([]);
  let name = $state('');
  let permissions = $state<string[]>([]);
  async function load() { roles = (await api<{ roles: typeof roles }>('GET', url)).roles; }
  onMount(() => void action.run(load));
  function create(event: SubmitEvent) {
    event.preventDefault();
    void action.run(async () => {
      await api('POST', url, { name, permissions });
      name = '';
      permissions = [];
      await load();
    });
  }
</script>

<svelte:head><title>{t('custom_roles')} · {brand.name}</title></svelte:head>
<div class="panel mt-6 max-w-3xl space-y-5">
  <h2 class="text-lg font-bold">{t('custom_roles')}</h2>
  <p class="text-stone-700">{t('custom_roles_hint')}</p>
  <form class="space-y-3" onsubmit={create}>
    <label class="block">{t('name')}<input required class="field" bind:value={name} maxlength="200" /></label>
    {#each grants as [key, label] (key)}
      <label class="flex items-center gap-2"><input type="checkbox" class="accent-brand" value={key} bind:group={permissions} />{t(label)}</label>
    {/each}
    <button class="button" disabled={action.busy || !permissions.length}>{t('create')}</button>
  </form>
  {#if action.error}<p role="alert" class="text-red-700">{action.error}</p>{/if}
  {#each roles as role (role.id)}
    <div class="flex items-center justify-between gap-3 border-t border-stone-200 pt-4">
      <div>
        <h3 class="font-semibold">{role.name}</h3>
        <p class="text-sm text-stone-600">{grants.filter(([p]) => role.permissions.includes(p)).map(([, label]) => t(label)).join(' · ')}</p>
      </div>
      <button class="link" disabled={action.busy} onclick={() => {
        if (confirm(t('remove_role', { name: role.name }))) void action.run(async () => {
          await api('DELETE', url + '/' + role.id);
          await load();
        });
      }}>{t('delete')}</button>
    </div>
  {/each}
</div>
