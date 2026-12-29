<script lang="ts">
  import type { Snippet } from 'svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import LanguageSwitch from '#lib/LanguageSwitch.svelte';

  let { children }: { children: Snippet } = $props();
</script>

<div class="mx-auto flex min-h-dvh max-w-sm flex-col justify-center px-4 py-10">
  <p class="mb-8 flex items-center gap-2 text-lg font-semibold">
    <img src={brand.logo ?? '/favicon.svg'} alt="" class="h-8 w-auto max-w-40 object-contain" />{brand.name}
  </p>
  <main>{@render children()}</main>
  <div class="mt-10 flex flex-wrap items-center justify-between gap-3 text-sm">
    <LanguageSwitch />
    <a class="link" href="/guide">{t('guide')}</a>
  </div>
</div>
