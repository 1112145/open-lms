<script lang="ts">
  import { api, errorText, type User, type UserPage } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import SearchBox from '#lib/SearchBox.svelte';
  import ImportForm from './ImportForm.svelte';
  import UserForm from './UserForm.svelte';
  import Waiting from './Waiting.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  // Starts from the loaded page and grows with "load more".
  let list = $derived(data.first);
  /** The user being edited, "new" for a new one, or null when the form is closed. */
  let editing = $state<User | 'new' | null>(null);
  let importing = $state(false);
  let query = $state('');
  let error = $state('');
  let busy = $state(false);

  function saved(user: User) {
    const known = list.users.some((u) => u.id === user.id);
    // A new user belongs at the end, so it is shown now only if the end is on the screen.
    if (known) list = { ...list, users: list.users.map((u) => (u.id === user.id ? user : u)) };
    else if (list.next === null) list = { ...list, users: [...list.users, user] };
    editing = null;
  }

  const load = (q: string, after = '') =>
    api<UserPage>('GET', `/api/users?q=${encodeURIComponent(q)}&after=${after}`);

  async function more() {
    busy = true;
    error = '';
    try {
      const page = await load(query, String(list.next));
      list = { users: [...list.users, ...page.users], next: page.next };
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  const status = (u: User) => (u.disabled ? 'disabled' : u.invited ? 'invited' : 'active');
</script>

<svelte:head><title>{t('users')} · {brand.name}</title></svelte:head>

<div class="flex flex-wrap items-center gap-x-5 gap-y-3">
  <h1 class="mr-auto text-2xl font-semibold">{t('users')}</h1>
  <a class="link" href="/api/users/export?format=xlsx" download>{t('export_excel')}</a>
  <a class="link" href="/api/users/export?format=csv" download>{t('export_csv')}</a>
  <button class="button-plain" onclick={() => (importing = true)}>{t('import')}</button>
  <button class="button" onclick={() => (editing = 'new')}>{t('add_user')}</button>
</div>

{#if importing}
  <ImportForm onclose={() => (importing = false)} onsaved={async () => void (list = await load(query))} />
{/if}
{#if editing}
  {#key editing}
    <UserForm user={editing === 'new' ? null : editing} onsaved={saved} onclose={() => (editing = null)} />
  {/key}
{/if}

<Waiting signups={data.signups} onapproved={async () => void (list = await load(query))} />
<SearchBox bind:query search={load} onresult={(page) => (list = page)} />

<!-- Rows become cards on narrow screens, so that nothing needs sideways scrolling. -->
<table class="mt-4 block w-full rounded-lg border border-stone-300 bg-white text-left sm:table">
  <thead class="hidden border-b border-stone-300 text-sm text-stone-600 sm:table-header-group">
    <tr>
      <th class="px-4 py-3 font-medium">{t('name')}</th>
      <th class="px-4 py-3 font-medium">{t('role')}</th>
      <th class="px-4 py-3 font-medium">{t('status')}</th>
      <th class="px-4 py-3"><span class="sr-only">{t('edit')}</span></th>
    </tr>
  </thead>
  <tbody class="block divide-y divide-stone-200 sm:table-row-group">
    {#each list.users as user (user.id)}
      <tr class="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 sm:table-row">
        <td class="w-full min-w-0 sm:w-auto sm:px-4 sm:py-3">
          <span class="block font-medium">{user.name}</span>
          <span class="block text-sm break-all text-stone-600">{user.email}</span>
        </td>
        <td class="sm:px-4 sm:py-3">{t(user.role)}</td>
        <td class="sm:px-4 sm:py-3 {user.disabled ? 'text-red-700' : ''}">{t(status(user))}</td>
        <td class="ml-auto text-right sm:px-4 sm:py-3">
          <button class="link" aria-label="{t('edit')}: {user.name}" onclick={() => (editing = user)}>{t('edit')}</button>
        </td>
      </tr>
    {/each}
  </tbody>
</table>
{#if list.users.length === 0}<p class="mt-4 text-stone-600">{t('no_results')}</p>{/if}
{#if error}<p class="mt-4 text-red-700" role="alert">{error}</p>{/if}
{#if list.next !== null}
  <button class="button-plain mt-4" disabled={busy} onclick={more}>{t(busy ? 'loading' : 'load_more')}</button>
{/if}
