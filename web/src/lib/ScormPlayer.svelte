<script lang="ts">
  import { onMount } from 'svelte';
  import { invalidateAll } from '$app/navigation';
  import { Action } from './action.svelte.ts';
  import { api } from './api.ts';
  import { t } from './i18n.svelte.ts';

  let { path, title, done }: { path: string; title: string; done: boolean } = $props();
  let frame = $state<HTMLIFrameElement>();
  type Launch = { url: string; items: string[] };
  let launch = $state<Launch>();
  let selected = $state(0);
  const action = new Action();
  function open(item: number) {
    return action.run(async () => {
      launch = await api<Launch>('POST', path + '/scorm', { item });
      selected = item;
    });
  }
  onMount(() => {
    void open(0);
    let timer: ReturnType<typeof setTimeout>;
    function message(event: MessageEvent) {
      if (!frame || event.source !== frame.contentWindow || !launch || event.origin !== new URL(launch.url).origin) return;
      if (event.data === 'scorm-error') action.error = t('scorm_save_error');
      if (!done && ['scorm-completed', 'scorm-ended'].includes(event.data)) {
        // Termination sends a beacon. Re-read the server's decision once it has arrived.
        clearTimeout(timer);
        timer = setTimeout(() => void invalidateAll(), event.data === 'scorm-ended' ? 800 : 0);
      }
    }
    window.addEventListener('message', message);
    return () => {
      window.removeEventListener('message', message);
      clearTimeout(timer);
    };
  });
</script>

{#if launch}
  {#if launch.items.length > 1}
    <label class="mb-3 block">{t('scorm_item')}
      <select class="field" value={selected} disabled={action.busy} onchange={(e) => open(Number(e.currentTarget.value))}>
        {#each launch.items as name, i (i)}<option value={i}>{i + 1}. {name}</option>{/each}
      </select>
    </label>
  {/if}
  <iframe
    class="h-[70dvh] w-full rounded-xl border border-stone-300 bg-white"
    bind:this={frame} src={launch.url} {title} sandbox="allow-scripts allow-same-origin allow-forms allow-modals"
    allow="fullscreen; unload" referrerpolicy="no-referrer"
  ></iframe>
  {#if !done}<p class="mt-2 text-sm text-stone-600">{t('scorm_progress')}</p>{/if}
{/if}
{#if action.error}<p role="alert" class="text-red-700">{action.error}</p>{/if}
