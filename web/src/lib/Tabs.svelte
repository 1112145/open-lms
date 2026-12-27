<script lang="ts">
  let { label, tabs }: { label: string; tabs: { href: string; label: string; current: boolean }[] } = $props();
</script>

<nav class="mt-5 flex flex-wrap gap-x-6 border-b border-stone-300" aria-label={label}>
  {#each tabs as { href, label, current } (href)}
    <a
      {href}
      aria-current={current ? 'page' : undefined}
      class="-mb-px border-b-2 py-2 {current ? 'border-brand font-semibold' : 'border-transparent text-stone-700'}">{label}</a
    >
  {/each}
</nav>
