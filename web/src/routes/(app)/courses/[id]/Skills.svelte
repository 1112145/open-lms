<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, roles, type Role } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';
  let { id }: { id: number } = $props();
  const url = $derived('/api/courses/' + id + '/skills');
  const action = new Action();
  type Link = { skill: string; roles: Role[] };
  let links = $state<Link[]>([]);
  let saved = $state(false);
  let ready = $state(false);
  onMount(() => void action.run(async () => {
    links = (await api<{ skills: Link[] }>('GET', url)).skills;
    ready = true;
  }));
  async function save(e: SubmitEvent) {
    e.preventDefault();
    saved = await action.run(() => api('PUT', url, { skills: links }));
  }
</script>

<form class="max-w-2xl space-y-5" onsubmit={save} oninput={() => (saved = false)}>
  <p class="text-stone-700">{t('skill_hint')}</p>
  {#each links as link, index (link)}
    <fieldset class="space-y-3 rounded border border-stone-300 bg-white p-4">
      <label class="block">{t('skill')}<input class="field" maxlength="200" required bind:value={link.skill} /></label>
      <div class="flex flex-wrap items-center gap-3">
        {#each roles as role (role)}
          <label><input type="checkbox" class="accent-brand" value={role} bind:group={link.roles} /> {t(role)}</label>
        {/each}
        <button type="button" class="link ml-auto" onclick={() => { links.splice(index, 1); saved = false; }}>{t('remove')}</button>
      </div>
    </fieldset>
  {/each}
  <div class="flex items-center gap-4">
    <button type="button" class="button-plain" disabled={!ready || links.length >= 30} onclick={() => { links.push({ skill: '', roles: ['learner'] }); saved = false; }}>{t('add_skill')}</button>
    <button class="button" disabled={!ready || action.busy || links.some((l) => !l.roles.length)}>{t('save')}</button>
    {#if saved}<span class="text-brand-dark" role="status">{t('saved')}</span>{/if}
  </div>
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
</form>
