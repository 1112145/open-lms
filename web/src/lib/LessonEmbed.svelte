<script lang="ts">
  import { untrack } from 'svelte';
  import { api, type OpenLesson } from './api.ts';
  import { t } from './i18n.svelte.ts';

  let { lesson, path }: { lesson: Pick<OpenLesson, 'title' | 'url' | 'player_url'>; path: string } = $props();

  let frame = $state<HTMLIFrameElement>();
  // Later copies of the lesson have another token. A video that plays must not start again then.
  const src = untrack(() => lesson.player_url ?? lesson.url);

  // The player of Open VOD asks for a new token shortly before the old one ends.
  async function renew({ source, origin, data }: MessageEvent) {
    if (!lesson.player_url || source !== frame?.contentWindow || origin !== new URL(src).origin) return;
    const message = JSON.parse(data);
    if (message.context !== 'open-vod' || message.type !== 'token-request') return;
    const { player_url } = await api<OpenLesson>('GET', path);
    const token = new URL(player_url!).searchParams.get('token');
    frame.contentWindow?.postMessage(JSON.stringify({ ...message, type: 'token', token }), origin);
  }
</script>

<!-- If it fails, the player asks again. -->
<svelte:window onmessage={(event) => renew(event).catch(() => {})} />

<!-- YouTube refuses to play when the referring page is hidden completely. -->
<iframe
  bind:this={frame}
  class="aspect-video w-full rounded-xl border border-stone-300"
  {src}
  title={lesson.title}
  allow="fullscreen; picture-in-picture; encrypted-media"
  referrerpolicy="strict-origin-when-cross-origin"
  sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-presentation"
></iframe>
{#if !lesson.player_url}
  <p class="mt-2"><a class="link" href={lesson.url} target="_blank" rel="noreferrer">{t('open_new_tab')}</a></p>
{/if}
