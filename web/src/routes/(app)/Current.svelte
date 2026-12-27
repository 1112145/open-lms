<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { api, type CurrentAnnouncement } from '#lib/api.ts';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import Linked from '#lib/Linked.svelte';

  let { announcements }: { announcements: CurrentAnnouncement[] } = $props();

  // More of them would push the courses off the screen. The next one follows when one is closed.
  const shown = 3;
  let list = $derived(announcements);
  const action = new Action();

  const close = (id: number) =>
    action.run(async () => {
      await api('POST', `/api/my/announcements/${id}/close`);
      list = list.filter((a) => a.id !== id);
    });
</script>

{#if list.length}
  <section class="mt-6 space-y-3" aria-label={t('announcements')}>
    {#each list.slice(0, shown) as a (a.id)}
      {const long = $derived(a.body.length > 400 || a.body.split('\n').length > 6)}
      <article class="rounded-lg bg-brand-soft px-5 py-4">
        <div class="flex items-start justify-between gap-4">
          <h2 class="font-semibold">{a.title}</h2>
          <button class="link" disabled={action.busy} aria-label="{t('close')}: {a.title}" onclick={() => close(a.id)}>{t('close')}</button>
        </div>
        <p class="text-sm text-stone-600">{formatDate(a.created_at)}</p>
        <div class={long ? 'line-clamp-4' : ''}><Linked text={a.body} /></div>
        {#if long}<p class="mt-2"><a class="link" href="/announcements" aria-label="{t('read_more')}: {a.title}">{t('read_more')}</a></p>{/if}
      </article>
    {/each}
    {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  </section>
{/if}
