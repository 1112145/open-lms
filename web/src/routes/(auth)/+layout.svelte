<script lang="ts">
  import type { Snippet } from 'svelte';
  import LanguageSwitch from '#lib/LanguageSwitch.svelte';

  let { children }: { children: Snippet } = $props();
</script>

<div class="mx-auto flex min-h-dvh max-w-sm flex-col justify-center px-4 py-10">
  <p class="mb-8 flex items-center gap-2 text-lg font-semibold">
    <img src="/favicon.svg" alt="" class="size-8" />Open LMS
  </p>
  <main>{@render children()}</main>
  <div class="mt-10"><LanguageSwitch /></div>
</div>
