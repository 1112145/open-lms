<script lang="ts">
  import type { Choice } from './find.ts';
  import Finder from './Finder.svelte';
  import { t } from './i18n.svelte.ts';
  import Icon from './Icon.svelte';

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
    <p class="font-semibold">{label}</p>
  {/if}
  {#if chosen.length}
    <ul class="mt-2 flex flex-wrap gap-2">
      {#each chosen as c (c.type + c.id)}
        <li class="flex items-center gap-2 rounded-lg bg-brand-soft py-1 pr-1.5 pl-3">
          {c.name}
          <button class="flex size-7 items-center justify-center rounded-md hover:bg-white" type="button" aria-label="{t('remove')}: {c.name}" onclick={() => (chosen = chosen.filter((x) => x !== c))}><Icon name="close" size="size-4" /></button>
        </li>
      {/each}
    </ul>
  {/if}
</div>
