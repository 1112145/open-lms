<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { formatTime, t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';

  const access = [
    ['users.read', 'read_users'], ['courses.read', 'read_courses'],
    ['progress.read', 'read_progress'], ['directory.sync', 'sync_directory'],
  ] as const;
  type Key = { id: number; name: string; created_at: string; owner: string; scopes: string[] };
  const action = new Action();
  let keys = $state<Key[]>([]);
  let name = $state('');
  let scopes = $state<string[]>([]);
  let issued = $state('');
  const url = '/api/settings/keys';
  async function load() {
    keys = (await api<{ keys: Key[] }>('GET', url)).keys;
  }
  onMount(() => void action.run(load));
  function create(event: SubmitEvent) {
    event.preventDefault();
    void action.run(async () => {
      issued = (await api<{ key: string }>('POST', url, { name, scopes })).key;
      name = '';
      scopes = [];
      await load();
    });
  }
  function revoke(key: Key) {
    if (confirm(t('confirm_delete', { name: key.name }))) void action.run(async () => {
      await api('DELETE', url + '/' + key.id);
      issued = '';
      await load();
    });
  }
</script>

<svelte:head><title>{t('api_keys')} · {brand.name}</title></svelte:head>
<section class="panel mt-6 max-w-3xl space-y-5">
  <h2 class="text-lg font-bold">{t('api_keys')}</h2>
  <p><a class="link inline-flex items-center gap-2" href="/api/openapi.yaml" download><Icon name="download" />OpenAPI</a></p>
  <form class="space-y-4" onsubmit={create}>
    <label class="block">{t('name')}<input class="field" required maxlength="200" bind:value={name} /></label>
    {#each access as [scope, label] (scope)}
      <label class="flex items-start gap-2"><input class="mt-1 size-4 accent-brand" type="checkbox" value={scope} bind:group={scopes} />{t(label)}</label>
    {/each}
    <button class="button" disabled={!scopes.length || action.busy}>{t('create')}</button>
  </form>
  {#if issued}
    <div class="rounded-xl bg-brand-soft p-4" role="status">
      <p>{t('key_once')}</p>
      <code class="my-3 block select-all wrap-anywhere">{issued}</code>
      <button class="link" onclick={() => (issued = '')}>{t('close')}</button>
    </div>
  {/if}
  {#if action.error}<p role="alert" class="text-red-700">{action.error}</p>{/if}
  <ul class="divide-y divide-stone-200">
    {#each keys as key (key.id)}
      <li class="flex flex-wrap items-center justify-between gap-3 py-4">
        <div>
          <strong>{key.name}</strong>
          <p class="text-sm text-stone-700">{key.owner} · {formatTime(key.created_at)}</p>
          <p class="text-sm text-stone-600">{key.scopes.join(' · ')}</p>
        </div>
        <button class="button-plain" disabled={action.busy} onclick={() => revoke(key)}>{t('revoke')}</button>
      </li>
    {/each}
  </ul>
</section>
