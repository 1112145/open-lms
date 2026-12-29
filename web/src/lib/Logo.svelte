<script lang="ts">
  import { brand } from './brand.svelte.ts';

  /** Nothing means the logo from the settings, and null the one of a site without its own. */
  let { picture = brand.logo, size = 'h-[34px]' }: { picture?: string | null; size?: string } = $props();
</script>

<!-- The background keeps a dark logo readable on the sidebar. -->
<img
  src={picture ?? '/favicon.svg'}
  alt=""
  class="w-auto max-w-40 shrink-0 rounded-[10px] object-contain {size} {picture ? 'bg-white p-1' : ''}"
/>
