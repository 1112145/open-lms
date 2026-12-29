<script lang="ts">
  import type { Snippet } from 'svelte';

  let { title, wide, onclose, children }: { title: string; wide?: boolean; onclose: () => void; children: Snippet } = $props();
  const id = $props.id();
</script>

<dialog
  {@attach (dialog) => dialog.showModal()}
  {onclose}
  aria-labelledby={id}
  class={['m-auto rounded-[20px] p-6 text-stone-900 backdrop:bg-pine-900/50', wide ? 'w-[min(44rem,calc(100%-2rem))]' : 'w-[min(28rem,calc(100%-2rem))]']}
>
  <h2 {id} class="text-xl font-bold">{title}</h2>
  {@render children()}
</dialog>
