<script lang="ts">
  /** The first letters of someone's first and last name. The name itself is written next to it. */
  let { name, look = 'size-[42px] bg-pine-100 text-pine-900' }: { name: string; look?: string } = $props();

  let letters = $derived.by(() => {
    const words = name.trim().split(/\s+/);
    return [words[0], words.length > 1 ? words.at(-1) : ''].map((word) => [...(word ?? '')][0] ?? '').join('');
  });
</script>

<span class="flex shrink-0 items-center justify-center rounded-full text-sm font-bold uppercase {look}" aria-hidden="true">{letters}</span>
