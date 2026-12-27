<script lang="ts">
  import type { Choice } from './find.ts';
  import Finder from './Finder.svelte';
  import { t } from './i18n.svelte.ts';

  type Props = {
    label: string;
    hint: string;
    find: (query: string) => Promise<Choice[]>;
    chosen: Choice[];
    /** How many can be chosen. */
    limit?: number;
  };
  let { label, hint, find, chosen = $bindable(), limit = Infinity }: Props = $props();
</script>

<div>
  {#if chosen.length < limit}
    <Finder {label} {hint} {find} taken={chosen} onchoose={(c) => (chosen = [...chosen, c])} />
  {:else}
    <p>{label}</p>
  {/if}
  {#if chosen.length}
    <ul class="mt-2 flex flex-wrap gap-2">
      {#each chosen as c (c.type + c.id)}
        <li class="flex items-center gap-2 rounded-md bg-brand-soft px-2 py-1">
          {c.name}
          <button type="button" aria-label="{t('remove')}: {c.name}" onclick={() => (chosen = chosen.filter((x) => x !== c))}>×</button>
        </li>
      {/each}
    </ul>
  {/if}
</div>
