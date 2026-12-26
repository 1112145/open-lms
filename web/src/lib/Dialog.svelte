<script lang="ts">
  import type { Snippet } from 'svelte';

  let { title, onclose, children }: { title: string; onclose: () => void; children: Snippet } = $props();
  const id = $props.id();
</script>

<dialog
  {@attach (dialog) => dialog.showModal()}
  {onclose}
  aria-labelledby={id}
  class="m-auto w-[min(28rem,calc(100%-2rem))] rounded-lg p-6 backdrop:bg-black/40"
>
  <h2 {id} class="text-xl font-semibold">{title}</h2>
  {@render children()}
</dialog>
