<script lang="ts">
  import { api } from '#lib/api.ts';
  import { Action } from '#lib/action.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  const action = new Action();
  let token = $state('');
  let removed = $state(false);
  function pair(enable: boolean) {
    void action.run(async () => {
      const result = await api<{ token: string }>(enable ? 'POST' : 'DELETE', '/api/my/device');
      token = result?.token ?? '';
      removed = !enable;
    });
  }
</script>
<svelte:head><title>{t('mobile_reader')}</title></svelte:head>
<main class="max-w-xl space-y-4">
  <h1 class="text-2xl font-semibold">{t('mobile_reader')}</h1>
  <p>{t('mobile_hint')}</p>
  <button class="button" disabled={action.busy} onclick={() => pair(true)}>{t('pair_device')}</button>
  <button class="button-plain" disabled={action.busy} onclick={() => pair(false)}>{t('disconnect_reader')}</button>
  {#if token}
    <p>{location.origin}</p>
    <label class="block">{t('reader_code')}<input class="field font-mono" readonly value={token} onclick={(e) => e.currentTarget.select()} /></label>
  {/if}
  {#if removed}<p role="status">{t('reader_disconnected')}</p>{/if}
  {#if action.error}<p role="alert" class="text-red-700">{action.error}</p>{/if}
</main>
