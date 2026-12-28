<script lang="ts">
  import Rankings from './Rankings.svelte';
  import { untrack } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, upload } from '#lib/api.ts';
  import { brand, type Brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';

  let form = $state(untrack(() => ({ name: brand.name, color: brand.color, domain: brand.domain })));
  /** A newly chosen picture, or null to remove the current one. */
  let logo = $state<{ id: string; preview: string } | null>();
  let saved = $state(false);
  const action = new Action();
  let picture = $derived(logo === null ? null : (logo?.preview ?? brand.logo));

  function choose(event: Event & { currentTarget: HTMLInputElement }) {
    const input = event.currentTarget;
    const file = input.files?.[0];
    if (!file) return;
    saved = false;
    action
      .run(async () => {
        const { id } = await upload(file, () => {});
        logo = { id, preview: `/api/files/${id}` };
      })
      .finally(() => (input.value = ''));
  }

  /** Accepts a pasted address, and writes a name with accents the way that computers expect it. */
  function host(text: string): string {
    const address = text.trim() && (text.includes('://') ? text : `https://${text}`);
    // The server refuses anything that is not a domain.
    return URL.canParse(address) ? new URL(address).host : text;
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    form.domain = host(form.domain);
    saved = await action.run(async () => {
      brand.set(await api<Brand>('PUT', '/api/branding', { ...form, logo_id: logo?.id ?? null, remove_logo: logo === null }));
      logo = undefined;
    });
  }
</script>

<svelte:head><title>{t('settings')} · {brand.name}</title></svelte:head>

<form class="mt-6 max-w-lg space-y-5" onsubmit={submit} oninput={() => (saved = false)}>
  <h2 class="text-lg font-semibold">{t('branding')}</h2>
  <div>
    <label class="block">{t('site_name')}
      <input class="field" maxlength="200" required aria-describedby="name-hint" bind:value={form.name} />
    </label>
    <p id="name-hint" class="mt-1 text-sm text-stone-600">{t('site_name_hint')}</p>
  </div>
  <label class="flex items-center gap-3">
    <input class="h-10 w-16 rounded-md border border-stone-400 bg-white p-1" type="color" bind:value={form.color} />{t('site_color')}
  </label>
  <div>
    <p>{t('logo')}</p>
    {#if picture}<img src={picture} alt={t('logo')} class="mt-2 h-16 max-w-full object-contain" />{/if}
    <div class="mt-2 flex flex-wrap items-center gap-4">
      <label class="button-plain inline-block cursor-pointer has-focus-visible:outline-2">
        {t('choose_logo')}
        <input class="sr-only" type="file" accept="image/png,image/jpeg,image/webp" disabled={action.busy} onchange={choose} />
      </label>
      {#if picture}<button type="button" class="link" onclick={() => ((logo = null), (saved = false))}>{t('remove_logo')}</button>{/if}
    </div>
  </div>
  <div>
    <label class="block">{t('domain')}
      <input class="field" readonly={!brand.main} placeholder={location.host} spellcheck="false" autocapitalize="off" aria-describedby="domain-hint" bind:value={form.domain} />
    </label>
    <p id="domain-hint" class="mt-1 text-sm text-stone-600">{t(brand.main ? 'domain_hint' : 'branch_domain')}</p>
  </div>
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <div class="flex items-center gap-4">
    <button class="button" disabled={action.busy}>{t('save')}</button>
    {#if saved}<span class="text-brand-dark" role="status">{t('saved')}</span>{/if}
  </div>
</form>
<Rankings />
