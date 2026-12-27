<script lang="ts">
  import type { Snippet } from 'svelte';

  let { title, wide, onclose, children }: { title: string; wide?: boolean; onclose: () => void; children: Snippet } = $props();
  const id = $props.id();
</script>

<dialog
  {@attach (dialog) => dialog.showModal()}
  {onclose}
  aria-labelledby={id}
  class={['m-auto rounded-lg p-6 backdrop:bg-black/40', wide ? 'w-[min(44rem,calc(100%-2rem))]' : 'w-[min(28rem,calc(100%-2rem))]']}
>
  <h2 {id} class="text-xl font-semibold">{title}</h2>
  {@render children()}
</dialog>
