<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { api, type AnnouncementPage } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import Linked from '#lib/Linked.svelte';
  import Head from '../Head.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let list = $derived(data.first);
  let manage = $derived(data.me.permissions.includes('announcements.manage'));
  const action = new Action();

  const more = () =>
    action.run(async () => {
      const page = await api<AnnouncementPage>('GET', `/api/announcements?before=${list.next}`);
      list = { announcements: [...list.announcements, ...page.announcements], next: page.next };
    });
</script>

<svelte:head><title>{t('announcements')} · {brand.name}</title></svelte:head>

<Head news={data.announcements} />
{#if manage}
  <p class="mt-6 text-right"><a class="button" href="/announcements/new"><Icon name="plus" weight={2.2} />{t('new_announcement')}</a></p>
{/if}

<ul class="card mt-6 divide-y divide-stone-200">
  {#each list.announcements as a (a.id)}
    <li class="px-5 py-5 md:px-6">
      <div class="flex items-baseline justify-between gap-6">
        <h2 class="text-lg font-bold">{a.title}</h2>
        {#if manage}<a class="link" href="/announcements/{a.id}" aria-label="{t('edit')}: {a.title}">{t('edit')}</a>{/if}
      </div>
      <p class="flex flex-wrap gap-x-4 text-sm text-stone-600">
        <span>{formatDate(a.created_at)}</span>
        {#if manage}
          <span>
            {#if a.everybody}{t('for_everybody')}{:else if a.groups}{t('for_groups', { groups: a.groups.map((g) => g.name).join(', ') })}{:else}{t('for_deleted_groups')}{/if}
          </span>
          {#if new Date(a.ends_at) > new Date()}<span>{t('shown_until', { date: formatDate(a.ends_at) })}</span>{/if}
        {/if}
      </p>
      <div class="mt-2"><Linked text={a.body} /></div>
    </li>
  {:else}
    <li class="px-4 py-10 text-center text-stone-600">{t('no_announcements')}</li>
  {/each}
</ul>
{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
{#if list.next !== null}
  <button class="button-plain mt-4" disabled={action.busy} onclick={more}>{t(action.busy ? 'loading' : 'load_more')}</button>
{/if}
