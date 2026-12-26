<script lang="ts">
  import { i18n, type Locale } from './i18n.svelte.ts';

  let { onchange }: { onchange?: (locale: Locale) => void } = $props();
  const languages: [Locale, string][] = [
    ['en', 'English'],
    ['vi', 'Tiếng Việt'],
  ];

  function choose(locale: Locale) {
    i18n.set(locale);
    onchange?.(locale);
  }
</script>

<div class="flex gap-3 text-sm">
  {#each languages as [locale, label] (locale)}
    <button
      type="button"
      lang={locale}
      class={i18n.locale === locale ? 'font-semibold' : 'text-stone-600 underline underline-offset-2'}
      aria-pressed={i18n.locale === locale}
      onclick={() => choose(locale)}>{label}</button
    >
  {/each}
</div>
