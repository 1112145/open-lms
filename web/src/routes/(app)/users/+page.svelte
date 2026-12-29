<script lang="ts">
  import { api, errorText, type User, type UserPage } from '#lib/api.ts';
  import Avatar from '#lib/Avatar.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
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

<div class="flex flex-wrap items-center gap-3">
  <h1 class="page-title mr-auto">{t('users')}</h1>
  <div class="flex flex-wrap gap-3">
    <button class="button-plain" onclick={() => (importing = true)}>{t('import')}</button>
    <button class="button" onclick={() => (editing = 'new')}><Icon name="plus" weight={2.2} />{t('add_user')}</button>
  </div>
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

<section class="card mt-6 overflow-hidden" aria-label={t('users')}>
  <div class="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 px-4 py-4 md:px-6">
    <SearchBox filled label={t('find_users')} bind:query search={load} onresult={(page) => (list = page)} />
    <div class="flex flex-wrap gap-x-5 gap-y-1">
      <a class="link inline-flex min-h-11 items-center gap-2" href="/api/users/export?format=xlsx" download><Icon name="download" />{t('export_excel')}</a>
      <a class="link inline-flex min-h-11 items-center gap-2" href="/api/users/export?format=csv" download><Icon name="download" />{t('export_csv')}</a>
    </div>
  </div>

  <!-- Rows become cards on narrow screens, so that nothing needs sideways scrolling. -->
  <table class="block w-full border-t border-stone-200 text-left lg:table">
    <thead class="hidden text-sm text-stone-600 lg:table-header-group">
      <tr>
        <th class="py-3 pr-4 pl-6 font-semibold">{t('name')}</th>
        <th class="px-4 py-3 font-semibold">{t('role')}</th>
        <th class="px-4 py-3 font-semibold">{t('status')}</th>
        <th class="py-3 pr-6 pl-4"><span class="sr-only">{t('edit')}</span></th>
      </tr>
    </thead>
    <tbody class="block lg:table-row-group">
      {#each list.users as user (user.id)}
        <tr class="flex flex-wrap items-center gap-x-3 gap-y-1.5 border-t border-stone-200 px-4 py-3 hover:bg-stone-50 lg:table-row">
          <td class="w-full min-w-0 lg:w-auto lg:py-3 lg:pr-4 lg:pl-6">
            <div class="flex items-center gap-3.5">
              <Avatar name={user.name} look="size-[42px] {user.role === 'admin' ? 'bg-pine-900 text-white' : 'bg-pine-100 text-pine-900'}" />
              <div class="min-w-0">
                <span class="block font-semibold wrap-anywhere">{user.name}</span>
                <span class="block text-sm break-all text-stone-600">{user.email}</span>
              </div>
            </div>
          </td>
          <td class="lg:px-4 lg:py-3">
            <span class="inline-block rounded-lg px-2.5 py-1 text-sm font-semibold {user.role === 'admin' ? 'bg-amber-200 text-amber-900' : 'bg-stone-200 text-stone-800'}">{t(user.role)}</span>
          </td>
          <td class="lg:px-4 lg:py-3 {status(user) === 'active' ? '' : 'text-stone-600'}">
            <span
              class="mr-2 inline-block size-[9px] rounded-full align-[0.05em] {status(user) === 'active' ? 'bg-[#1f9a7f]' : user.disabled ? 'border-2 border-stone-500' : 'bg-amber-400'}"
              aria-hidden="true"
            ></span>{t(status(user))}
          </td>
          <td class="ml-auto text-right lg:py-3 lg:pr-6 lg:pl-4">
            <button class="link min-h-11 px-1" aria-label="{t('edit')}: {user.name}" onclick={() => (editing = user)}>{t('edit')}</button>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
  {#if list.users.length === 0}<p class="border-t border-stone-200 px-6 py-10 text-center text-stone-600">{t('no_results')}</p>{/if}
</section>
{#if list.users.length && list.next === null}<p class="mt-3 px-1 text-sm text-stone-600">{t('users_count', { count: list.users.length })}</p>{/if}
{#if error}<p class="mt-4 text-red-700" role="alert">{error}</p>{/if}
{#if list.next !== null}
  <button class="button-plain mt-4" disabled={busy} onclick={more}>{t(busy ? 'loading' : 'load_more')}</button>
{/if}
