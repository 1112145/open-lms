<script lang="ts">
  /** Plain text in which web addresses are links. */
  let { text }: { text: string } = $props();

  // Every second part is an address, without the punctuation that follows it.
  let parts = $derived(text.split(/(https?:\/\/[^\s<>"]*[^\s<>"'.,;:!?)\]])/));
</script>

{#if text}
  <p class="max-w-prose wrap-anywhere whitespace-pre-line">
    {#each parts as part, i (i)}{#if i % 2}<a class="link underline" href={part} rel="noopener">{part}</a>{:else}{part}{/if}{/each}
  </p>
{/if}
