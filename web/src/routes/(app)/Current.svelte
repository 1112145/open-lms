<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { api, type CurrentAnnouncement, type MyCourseItem } from '#lib/api.ts';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import Linked from '#lib/Linked.svelte';

  let { news = $bindable(), soon }: { news: CurrentAnnouncement[]; /** Courses that are due in a few days. */ soon: MyCourseItem[] } = $props();

  // More of them would push the courses off the screen. The next one follows when one is closed.
  const shown = 3;
  const action = new Action();

  const close = (id: number) =>
    action.run(async () => {
      await api('POST', `/api/my/announcements/${id}/close`);
      news = news.filter((a) => a.id !== id);
    });
</script>

<section class="panel" aria-labelledby="news">
  <div class="flex flex-wrap items-baseline justify-between gap-x-4">
    <h2 id="news" class="text-lg font-bold">{t('new_announcements')}</h2>
    <a class="link underline" href="/announcements">{t('see_all')}</a>
  </div>
  <div class="mt-4 space-y-4">
    {#each soon as course (course.id)}
      <div class="flex gap-3.5">
        <span class="flex size-10 shrink-0 items-center justify-center rounded-xl bg-amber-200 text-amber-800"><Icon name="clock" size="size-5" weight={1.8} /></span>
        <div class="min-w-0">
          <p class="font-semibold wrap-anywhere">{t('due_soon', { title: course.title })}</p>
          <p class="text-sm text-stone-600">{t('due', { date: formatDate(course.due_at!) })}</p>
        </div>
      </div>
    {/each}
    {#each news.slice(0, shown) as a (a.id)}
      {const long = $derived(a.body.length > 400 || a.body.split('\n').length > 6)}
      <article class="flex gap-3.5">
        <span class="flex size-10 shrink-0 items-center justify-center rounded-xl bg-pine-50 text-pine-600"><Icon name="bell" size="size-5" weight={1.8} /></span>
        <div class="min-w-0 grow">
          <h3 class="font-semibold wrap-anywhere">{a.title}</h3>
          <p class="text-sm text-stone-600">{formatDate(a.created_at)}</p>
          <div class="mt-1 {long ? 'line-clamp-4' : ''}"><Linked text={a.body} /></div>
          {#if long}<p class="mt-1"><a class="link" href="/announcements" aria-label="{t('read_more')}: {a.title}">{t('read_more')}</a></p>{/if}
        </div>
        <button class="button-icon -mt-2 -mr-2" disabled={action.busy} aria-label="{t('close')}: {a.title}" onclick={() => close(a.id)}><Icon name="close" /></button>
      </article>
    {:else}
      {#if !soon.length}<p class="text-stone-600">{t('nothing_new')}</p>{/if}
    {/each}
    {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  </div>
</section>
