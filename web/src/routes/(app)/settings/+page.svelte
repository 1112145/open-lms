<script lang="ts">
  import { untrack } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, upload } from '#lib/api.ts';
  import { brand, type Brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import Logo from '#lib/Logo.svelte';
  import ProgressBar from '#lib/ProgressBar.svelte';
  import Rankings from './Rankings.svelte';

  const colors = [
    ['#12695c', 'color_green'],
    ['#1f5fa8', 'color_blue'],
    ['#7a3e78', 'color_plum'],
    ['#a8481a', 'color_clay'],
    ['#1c0a02', 'color_brown'],
  ] as const;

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

<div class="mt-6 grid items-start gap-6 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
  <div class="space-y-6">
    <form class="panel space-y-6" onsubmit={submit} oninput={() => (saved = false)}>
      <h2 class="text-lg font-bold">{t('branding')}</h2>
      <div>
        <label class="block">{t('site_name')}
          <input class="field" maxlength="200" required aria-describedby="name-hint" bind:value={form.name} />
        </label>
        <p id="name-hint" class="mt-1.5 text-sm text-stone-600">{t('site_name_hint')}</p>
      </div>
      <fieldset>
        <legend class="font-semibold">{t('site_color')}</legend>
        <div class="mt-2.5 flex flex-wrap items-center gap-3.5">
          {#each colors as [value, label] (value)}
            <label
              class="flex size-12 cursor-pointer items-center justify-center rounded-[14px] border-3 border-white text-white ring-2 ring-stone-300 has-checked:ring-(--color) has-focus-visible:outline-3 has-focus-visible:outline-offset-4 has-focus-visible:outline-amber-400"
              style:--color={value}
              style:background={value}
              title={t(label)}
            >
              <input class="sr-only" type="radio" name="color" {value} aria-label={t(label)} bind:group={form.color} />
              {#if form.color === value}<Icon name="check" size="size-5" weight={2.6} />{/if}
            </label>
          {/each}
          <label class="flex items-center gap-2.5">
            <input class="size-12 cursor-pointer rounded-[14px] border border-stone-400 bg-white p-1" type="color" bind:value={form.color} />{t('other_color')}
          </label>
        </div>
      </fieldset>
      <div>
        <p class="font-semibold">{t('logo')}</p>
        <div class="mt-2 flex flex-wrap items-center gap-4">
          <Logo {picture} size="h-13" />
          <label class="button-plain cursor-pointer has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-amber-400">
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
        <p id="domain-hint" class="mt-1.5 text-sm text-stone-600">{t(brand.main ? 'domain_hint' : 'branch_domain')}</p>
      </div>
      {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
      <div class="flex items-center gap-4">
        <button class="button" disabled={action.busy}>{t('save')}</button>
        {#if saved}<span class="font-semibold text-brand-dark" role="status">{t('saved')}</span>{/if}
      </div>
    </form>
    <Rankings />
  </div>

  <section class="panel" aria-labelledby="preview">
    <h2 id="preview" class="text-lg font-bold">{t('preview')}</h2>
    <div class="mt-4 box overflow-hidden" style:--color-brand={form.color} inert>
      <div class="flex min-h-14 items-center gap-2.5 bg-pine-900 px-4 py-2.5 font-bold text-white">
        <Logo {picture} /><span class="min-w-0 wrap-anywhere">{form.name}</span>
      </div>
      <div class="space-y-4 p-5">
        <p class="text-xl font-bold">{t('preview_course')}</p>
        <ProgressBar value={1} max={2} label={t('progress_of', { done: 2, total: 4 })} />
        <div class="flex flex-wrap items-center gap-5">
          <span class="button">{t('continue_course')}</span><span class="link">{t('details')}</span>
        </div>
      </div>
    </div>
  </section>
</div>
