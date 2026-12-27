<script lang="ts">
  import { goto, invalidateAll } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type GroupDetail } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { type Choice, findPeople } from '#lib/find.ts';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import Picker from '#lib/Picker.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let group = $derived(data.group);
  let path = $derived(`/api/groups/${group.id}`);
  let open = $state<'add' | 'rename' | null>(null);
  let chosen = $state<Choice[]>([]);
  let name = $state('');
  const action = new Action();

  async function change(work: () => Promise<void>) {
    const ok = await action.run(async () => {
      await work();
      await invalidateAll();
    });
    if (ok) open = null;
  }

  function add(event: SubmitEvent) {
    event.preventDefault();
    change(() => api('POST', `${path}/members`, { user_ids: chosen.map((c) => c.id) }));
  }

  function rename(event: SubmitEvent) {
    event.preventDefault();
    change(() => api('PUT', path, { name }));
  }

  function remove() {
    if (!confirm(t('confirm_delete', { name: group.name }))) return;
    action.run(async () => {
      await api('DELETE', path);
      await goto('/groups');
    });
  }

  const more = () =>
    action.run(async () => {
      const page = await api<GroupDetail>('GET', `${path}?after=${group.next}`);
      group = { ...page, members: [...group.members, ...page.members] };
    });
</script>

<svelte:head><title>{group.name} · {brand.name}</title></svelte:head>

<p><a class="link" href="/groups">← {t('groups')}</a></p>
<div class="mt-2 flex flex-wrap items-center gap-x-5 gap-y-3">
  <h1 class="text-2xl font-semibold">{group.name}</h1>
  <button class="link" onclick={() => ((name = group.name), (open = 'rename'))}>{t('rename')}</button>
  <button class="text-red-700 underline underline-offset-2" onclick={remove}>{t('delete_group')}</button>
</div>

{#if open}
  <Dialog title={t(open === 'add' ? 'add_members' : 'rename')} onclose={() => (open = null)}>
    <form class="mt-5 space-y-4" onsubmit={open === 'add' ? add : rename}>
      {#if open === 'add'}
        <Picker label={t('members')} hint={t('assign_hint')} find={findPeople} bind:chosen />
      {:else}
        <label class="block">{t('group_name')}<input class="field" maxlength="200" required bind:value={name} /></label>
      {/if}
      {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
      <div class="flex justify-end gap-3">
        <button type="button" class="button-plain" onclick={() => (open = null)}>{t('cancel')}</button>
        <button class="button" disabled={action.busy || (open === 'add' && !chosen.length)}>{t('save')}</button>
      </div>
    </form>
  </Dialog>
{:else if action.error}
  <p class="mt-4 text-red-700" role="alert">{action.error}</p>
{/if}

<section class="mt-8">
  <div class="flex items-center justify-between gap-4">
    <h2 class="text-lg font-semibold">{t('members')}</h2>
    <button class="button" onclick={() => ((chosen = []), (open = 'add'))}>{t('add_members')}</button>
  </div>
  <ul class="mt-3 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
    {#each group.members as person (person.id)}
      <li class="flex items-center justify-between gap-4 px-4 py-3">
        <div class="min-w-0">
          <span class="block font-medium">{person.name}</span>
          <span class="block text-sm break-all text-stone-600">{person.email}</span>
        </div>
        <button
          class="link"
          aria-label="{t('remove')}: {person.name}"
          onclick={() => change(() => api('DELETE', `${path}/members/${person.id}`))}>{t('remove')}</button
        >
      </li>
    {:else}
      <li class="px-4 py-8 text-center text-stone-600">{t('no_members')}</li>
    {/each}
  </ul>
  {#if group.next !== null}
    <button class="button-plain mt-4" disabled={action.busy} onclick={more}>{t('load_more')}</button>
  {/if}
</section>

{#snippet given(kind: 'courses' | 'paths', hint: string, items: { id: number; name: string; due_at: string | null }[])}
  {#if items.length}
    <section class="mt-8">
      <h2 class="text-lg font-semibold">{t(kind)}</h2>
      <p class="text-stone-600">{hint}</p>
      <ul class="mt-3 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
        {#each items as item (item.id)}
          <li class="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3">
            <a class="grow text-brand-dark underline underline-offset-2" href="/{kind}/{item.id}">{item.name}</a>
            {#if item.due_at}
              <span class="text-sm text-stone-600">{t('due', { date: formatDate(item.due_at) })}</span>
            {/if}
            <button
              class="link"
              aria-label="{t('remove')}: {item.name}"
              onclick={() => change(() => api('DELETE', `${path}/${kind}/${item.id}`))}>{t('remove')}</button
            >
          </li>
        {/each}
      </ul>
    </section>
  {/if}
{/snippet}
{@render given('paths', t('group_paths_hint'), group.paths)}
{@render given('courses', t('group_courses_hint'), group.courses.map((c) => ({ ...c, name: c.title })))}
