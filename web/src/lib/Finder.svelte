<script lang="ts">
  import type { Choice } from './find.ts';
  import { t } from './i18n.svelte.ts';

  type Props = {
    label: string;
    hint: string;
    find: (query: string) => Promise<Choice[]>;
    /** What has been chosen before and is not offered again. */
    taken: Choice[];
    onchoose: (choice: Choice) => void;
  };
  let { label, hint, find, taken, onchoose }: Props = $props();

  let query = $state('');
  let found = $state<Choice[] | null>(null);
  let latest = 0;
  let timer: ReturnType<typeof setTimeout>;

  function type() {
    clearTimeout(timer);
    const mine = ++latest;
    if (!query.trim()) {
      found = null;
      return;
    }
    timer = setTimeout(async () => {
      const all = await find(query).catch(() => []);
      // A slow answer must not replace the answer to a newer search.
      if (mine === latest) found = all.filter((c) => !taken.some((x) => x.type === c.type && x.id === c.id));
    }, 200);
  }

  function choose(c: Choice) {
    query = '';
    found = null;
    latest++;
    onchoose(c);
  }
</script>

<div>
  <label class="block">{label}
    <input class="field" type="search" autocomplete="off" placeholder={hint} bind:value={query} oninput={type} />
  </label>
  {#if found}
    <ul class="mt-1 max-h-48 overflow-y-auto rounded-xl border border-stone-300 bg-white">
      {#each found as c (c.type + c.id)}
        <li>
          <button type="button" class="block w-full px-3 py-2 text-left hover:bg-stone-100" onclick={() => choose(c)}>
            {c.name} <span class="text-sm text-stone-600">{c.detail}</span>
          </button>
        </li>
      {:else}
        <li class="px-3 py-2 text-stone-600">{t('no_results')}</li>
      {/each}
    </ul>
  {/if}
</div>
