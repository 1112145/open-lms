<script lang="ts">
  import { untrack } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type SignUpSettings } from '#lib/api.ts';
  import { brand, loadBrand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let form = $state(untrack(() => ({ ...data.settings, domains: data.settings.domains.join(', ') })));
  let saved = $state(false);
  const action = new Action();

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    saved = await action.run(async () => {
      const domains = form.domains.split(/[\s,;]+/).filter(Boolean);
      const now = await api<SignUpSettings>('PUT', '/api/settings/sign-up', { ...form, domains });
      form.domains = now.domains.join(', ');
      // The sign-in page shows or hides the link.
      await loadBrand();
    });
  }
</script>

<svelte:head><title>{t('sign_up_tab')} · {brand.name}</title></svelte:head>

<form class="mt-6 max-w-lg space-y-6" onsubmit={submit} oninput={() => (saved = false)}>
  <div>
    <label class="flex items-baseline gap-2 font-semibold">
      <input type="checkbox" aria-describedby="open-hint" bind:checked={form.open} />{t('sign_up_open')}
    </label>
    <p id="open-hint" class="mt-1 text-sm text-stone-600">{t('sign_up_open_hint')}</p>
  </div>
  {#if form.open}
    <div>
      <label class="block font-semibold">{t('allowed_domains')}
        <input class="field font-normal" autocomplete="off" autocapitalize="none" spellcheck="false" aria-describedby="domains-hint" bind:value={form.domains} />
      </label>
      <p id="domains-hint" class="mt-1 text-sm text-stone-600">{t('allowed_domains_hint')}</p>
    </div>
    <label class="flex items-baseline gap-2 font-semibold">
      <input type="checkbox" bind:checked={form.approval} />{t('sign_up_approval')}
    </label>
    {#if !form.approval && !form.domains.trim()}
      <p class="rounded-md bg-amber-50 p-3 text-amber-900" role="status">{t('sign_up_anyone')}</p>
    {/if}
  {/if}
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <div class="flex items-center gap-4">
    <button class="button" disabled={action.busy}>{t('save')}</button>
    {#if saved}<span class="text-brand-dark" role="status">{t('saved')}</span>{/if}
  </div>
</form>
