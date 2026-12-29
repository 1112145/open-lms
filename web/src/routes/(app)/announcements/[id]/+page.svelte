<script lang="ts">
  import { untrack } from 'svelte';
  import { goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import Back from '#lib/Back.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { type Choice, findGroups, ids } from '#lib/find.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Picker from '#lib/Picker.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  const known = untrack(() => data.announcement);
  /** The day as the date field wants it, in the time zone of this device. */
  const day = (date: Date) => new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 10);
  let title = $state(known?.title ?? '');
  let body = $state(known?.body ?? '');
  let some = $state(!!known && !known.everybody);
  let groups = $state<Choice[]>((known?.groups ?? []).map((g) => ({ type: 'group', id: g.id, name: g.name, detail: '' })));
  let until = $state(day(known ? new Date(known.ends_at) : new Date(Date.now() + 14 * 86_400_000)));
  let email = $state(false);
  const action = new Action();
  let heading = $derived(t(known ? 'edit_announcement' : 'new_announcement'));

  function submit(event: SubmitEvent) {
    event.preventDefault();
    const form = { title, body, group_ids: some ? ids(groups, 'group') : [], ends_at: new Date(`${until}T23:59:59`).toISOString() };
    void action.run(async () => {
      await (known ? api('PUT', `/api/announcements/${known.id}`, form) : api('POST', '/api/announcements', { ...form, email }));
      await goto('/announcements');
    });
  }

  function remove() {
    if (!confirm(t('confirm_delete', { name: known!.title }))) return;
    void action.run(async () => {
      await api('DELETE', `/api/announcements/${known!.id}`);
      await goto('/announcements');
    });
  }
</script>

<svelte:head><title>{heading} · {brand.name}</title></svelte:head>

<Back href="/announcements" label={t('announcements')} />
<h1 class="page-title">{heading}</h1>
<form class="panel mt-6 max-w-3xl space-y-5" onsubmit={submit}>
  <label class="block">{t('title')}<input class="field" maxlength="200" required bind:value={title} /></label>
  <div>
    <label class="block">{t('content')}
      <textarea class="field" rows="6" maxlength="10000" aria-describedby="links-hint" bind:value={body}></textarea>
    </label>
    <p id="links-hint" class="mt-1 text-sm text-stone-600">{t('links_hint')}</p>
  </div>
  <fieldset class="space-y-2">
    <legend class="font-semibold">{t('announcement_for')}</legend>
    <label class="flex items-center gap-2"><input type="radio" bind:group={some} value={false} />{t('everybody')}</label>
    <label class="flex items-center gap-2"><input type="radio" bind:group={some} value={true} />{t('some_groups')}</label>
    {#if some}<Picker label={t('choose_group')} hint={t('find_group')} find={findGroups} bind:chosen={groups} />{/if}
  </fieldset>
  <label class="block">{t('show_until')}<input class="field" type="date" required bind:value={until} /></label>
  {#if !known}
    <label class="flex items-center gap-2"><input type="checkbox" bind:checked={email} />{t('announcement_email')}</label>
  {/if}
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <div class="flex items-center gap-4">
    <button class="button" disabled={action.busy || (some && !groups.length)}>{t(known ? 'save' : 'post')}</button>
    <a class="button-plain" href="/announcements">{t('cancel')}</a>
    {#if known}<button type="button" class="ml-auto font-semibold text-red-700 underline-offset-2 hover:underline" disabled={action.busy} onclick={remove}>{t('delete')}</button>{/if}
  </div>
</form>
