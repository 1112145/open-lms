<script lang="ts">
  import { onMount } from 'svelte';
  import { invalidateAll } from '$app/navigation';
  import { Action } from './action.svelte.ts';
  import { api } from './api.ts';
  import { t } from './i18n.svelte.ts';

  let { path, done }: { path: string; done: boolean } = $props();
  const outline = new Action();
  const status = new Action();
  let titles = $state<string[]>([]);
  let launched = $state(false);
  let incomplete = $state(false);

  function load() {
    return outline.run(async () => {
      titles = (await api<{ titles: string[] }>('GET', path + '/cmi5/units')).titles;
    });
  }

  function check() {
    return status.run(async () => {
      incomplete = false;
      const result = await api<{ completed: boolean }>('POST', path + '/cmi5');
      if (result.completed) await invalidateAll();
      else incomplete = true;
    });
  }

  onMount(() => {
    void load();
    // The player opens in a separate tab. Re-check its registration on return,
    // leaving a manual check available if the player is still saving progress.
    function resume() {
      if (launched && !done && document.visibilityState === 'visible') {
        launched = false;
        void check();
      }
    }
    window.addEventListener('focus', resume);
    document.addEventListener('visibilitychange', resume);
    return () => {
      window.removeEventListener('focus', resume);
      document.removeEventListener('visibilitychange', resume);
    };
  });
</script>

<section class="max-w-2xl space-y-4" aria-label={t('cmi5_units')}>
  <h2 class="text-lg font-semibold">{t('cmi5_units')}</h2>
  {#if outline.busy}
    <p role="status">{t('loading')}</p>
  {:else if outline.error}
    <p class="text-red-700" role="alert">{outline.error}</p>
    <button class="button-plain" onclick={load}>{t('retry')}</button>
  {/if}
  <ol class="divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white" aria-busy={outline.busy}>
    {#each titles as title, index (index)}
      <li class="flex flex-wrap items-center justify-between gap-3 p-4">
        <span class="min-w-0 flex-1 basis-48 wrap-anywhere">{index + 1}. {title || t('cmi5_unit')}</span>
        <a class="button-plain" target="_blank" rel="noreferrer" href={path + '/cmi5?unit=' + index}
          aria-label={t('launch_tool') + ' · ' + (index + 1) + ' ' + title}
          onclick={() => { launched = true; incomplete = false; }}>{t('launch_tool')} ↗</a>
      </li>
    {/each}
  </ol>
  {#if !done && titles.length}
    <button class="button" disabled={status.busy} onclick={check}>{t(status.busy ? 'cmi5_sync' : 'check_completion')}</button>
    {#if incomplete}<p role="status">{t('cmi5_incomplete')}</p>{/if}
    {#if status.error}<p role="alert" class="text-red-700">{status.error}</p>{/if}
  {/if}
</section>
