<script lang="ts">
  type Tab = { href: string; label: string; current: boolean; /** How much is new there. */ count?: number };
  let { label, tabs }: { label: string; tabs: Tab[] } = $props();
</script>

<nav class="flex w-fit flex-wrap gap-1 rounded-xl bg-stone-200 p-1" aria-label={label}>
  {#each tabs as { href, label, current, count } (href)}
    <a
      {href}
      aria-current={current ? 'page' : undefined}
      class="flex min-h-10 items-center gap-2 rounded-[9px] px-4 {current
        ? 'bg-white font-semibold'
        : 'font-medium text-stone-700 hover:text-stone-900'}"
      >{label}{#if count}
        <span class="min-w-5 rounded-full bg-amber-400 px-1.5 text-center text-xs leading-5 font-bold text-stone-900">{count}</span>
      {/if}</a
    >
  {/each}
</nav>
