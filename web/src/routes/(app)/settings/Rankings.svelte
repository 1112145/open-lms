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

<section class="mt-8 max-w-lg space-y-2 border-t border-stone-300 pt-5">
  <h2 class="text-lg font-semibold">{t('leaderboard')}</h2>
  <label class="flex items-start gap-2">
    <input type="checkbox" class="mt-1 size-4 shrink-0 accent-brand" disabled={action.busy || enabled === undefined} checked={enabled ?? false} onchange={(e) => { e.currentTarget.checked = !!enabled; change(); }} />
    {t('rankings_hint')}
  </label>
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
</section>
