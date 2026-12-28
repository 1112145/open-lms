<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from './action.svelte.ts';
  import { api } from './api.ts';
  import { formatTime, t } from './i18n.svelte.ts';

  let { id, recipient }: { id: number; recipient?: { id: number; name: string } } = $props();
  type Post = {
    id: number; name: string; time: string; body: string; rating: number;
    learner_id: number | null; learner: string; mine: boolean;
  };
  type Feed = {
    posts: Post[]; moderator: boolean; can_rate: boolean; me: number;
    stars: number; reviews: number; next: number | null;
  };
  const action = new Action();
  let list = $state<Feed>();
  let privateTo = $state<{ id: number; name: string }>();
  let body = $state('');
  let rating = $state(0);
  let form = $state<HTMLFormElement>();
  const url = $derived('/api/courses/' + id + '/posts');

  async function load(before?: number) {
    const page = await api<Feed>('GET', url + '?before=' + (before ?? ''));
    list = before && list ? { ...page, posts: [...list.posts, ...page.posts] } : page;
  }

  onMount(() => {
    privateTo = recipient;
    void action.run(() => load());
  });

  function submit(e: SubmitEvent) {
    e.preventDefault();
    void action.run(async () => {
      await api('POST', url, { body, rating, learner_id: privateTo?.id ?? null });
      body = '';
      rating = 0;
      await load();
    });
  }
  function remove(post: Post) {
    if (!confirm(t('remove_post'))) return;
    void action.run(async () => {
      await api('DELETE', url + '/' + post.id);
      await load();
    });
  }
</script>

<div class="max-w-2xl space-y-4">
  {#if list}
    <p class="text-sm font-medium text-stone-700">
      {list.reviews ? '★ ' + list.stars.toFixed(1) + ' / 5 · ' + t('review_count', { count: list.reviews }) : t('no_reviews')}
    </p>
    <form bind:this={form} onsubmit={submit} class="space-y-3">
      <label class="block">
        {privateTo ? t('private_for', { name: privateTo.name }) : t('public_message')}
        <textarea class="field" rows="3" maxlength="3000" required={!rating} bind:value={body}></textarea>
      </label>
      <div class="flex flex-wrap items-center gap-3">
        <button class="button" disabled={action.busy}>{t(privateTo ? 'send_private' : 'post')}</button>
        {#if privateTo}
          <button type="button" class="link" onclick={() => { privateTo = undefined; body = ''; }}>{t('cancel')}</button>
        {:else}
          {#if !list.moderator}
            <button type="button" class="link" onclick={() => { privateTo = { id: list!.me, name: t('instructor') }; rating = 0; }}>{t('message_teacher')}</button>
          {/if}
          {#if list.can_rate}
            <select class="rounded border border-stone-300 p-2" bind:value={rating} aria-label={t('survey_rating')}>
              <option value={0}>{t('no_rating')}</option>
              {#each [1, 2, 3, 4, 5] as stars (stars)}<option value={stars}>{'★'.repeat(stars)}</option>{/each}
            </select>
          {/if}
        {/if}
      </div>
    </form>
    <ol class="divide-y divide-stone-200">
      {#each list.posts as post (post.id)}
        <li class="py-4">
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
            <strong>{post.name}</strong>
            <time class="text-stone-600" datetime={post.time}>{formatTime(post.time)}</time>
            {#if post.rating}<span class="text-amber-700">{'★'.repeat(post.rating)}</span>{/if}
            {#if post.learner_id}
              <button class="link" onclick={() => {
                if (privateTo?.id !== post.learner_id) body = '';
                privateTo = { id: post.learner_id!, name: list!.moderator ? post.learner : t('instructor') };
                rating = 0;
                form?.querySelector('textarea')?.focus();
              }}>{t('reply_private', { name: list.moderator ? post.learner : t('instructor') })}</button>
            {/if}
            {#if post.mine || list.moderator}
              <button class="link ml-auto" disabled={action.busy} onclick={() => remove(post)}>{t('delete')}</button>
            {/if}
          </div>
          <p class="mt-2 wrap-anywhere whitespace-pre-line">{post.body}</p>
        </li>
      {/each}
    </ol>
    {#if list.next}<button class="button-plain" disabled={action.busy} onclick={() => action.run(() => load(list!.next!))}>{t('load_more')}</button>{/if}
  {/if}
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
</div>
