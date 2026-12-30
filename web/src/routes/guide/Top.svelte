<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Me } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import type { Locale } from '#lib/i18n.svelte.ts';
  import LanguageSwitch from '#lib/LanguageSwitch.svelte';

  let { me }: { me: Me | null } = $props();

  const language = new Action();

  function choose(locale: Locale) {
    if (me) void language.run(() => api('PUT', '/api/me/locale', { locale }));
  }
</script>

<header class="border-b border-stone-200 bg-white">
  <div class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 px-4 py-4">
    <a href={me ? '/' : '/login'} class="flex min-w-0 items-center gap-2 font-semibold">
      <img src={brand.logo ?? '/favicon.svg'} alt="" class="h-7 max-w-32 object-contain" />
      <span class="truncate">{brand.name}</span>
    </a>
    <fieldset disabled={language.busy}><LanguageSwitch onchange={choose} /></fieldset>
  </div>
  {#if language.error}<p class="mx-auto max-w-5xl px-4 pb-3 text-red-700" role="alert">{language.error}</p>{/if}
</header>
