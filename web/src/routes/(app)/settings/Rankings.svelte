<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '#lib/api.ts';
  import { Action } from '#lib/action.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  const action = new Action();
  let enabled = $state<boolean>();
  onMount(() => void action.run(async () => {
    enabled = (await api<{ enabled: boolean }>('GET', '/api/my/profile')).enabled;
  }));
  function change() {
    void action.run(async () => {
      await api('PUT', '/api/settings/rankings', { enabled: !enabled });
      enabled = !enabled;
    });
  }
</script>

<section class="panel">
  <label class="flex items-center justify-between gap-6">
    <span>
      <span class="block text-lg font-bold">{t('leaderboard')}</span>
      <span class="mt-1 block text-stone-600">{t('rankings_hint')}</span>
    </span>
    <input type="checkbox" class="switch" disabled={action.busy || enabled === undefined} checked={enabled ?? false} onchange={(e) => { e.currentTarget.checked = !!enabled; change(); }} />
  </label>
  {#if action.error}<p class="mt-3 text-red-700" role="alert">{action.error}</p>{/if}
</section>
