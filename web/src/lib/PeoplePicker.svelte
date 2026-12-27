<script lang="ts" module>
  export type Choice = { type: 'person' | 'group'; id: number; name: string; detail: string };
</script>

<script lang="ts">
  import { api, type Group, type Person } from './api.ts';
  import { t } from './i18n.svelte.ts';

  type Props = {
    label: string;
    chosen: Choice[];
    groups?: boolean;
    /** How many can be chosen. */
    limit?: number;
  };
  let { label, chosen = $bindable(), groups = false, limit = Infinity }: Props = $props();

  let query = $state('');
  let found = $state<Choice[] | null>(null);
  let latest = 0;
  let timer: ReturnType<typeof setTimeout>;

  const key = (c: Choice) => c.type + c.id;

  function type() {
    clearTimeout(timer);
    const mine = ++latest;
    if (!query.trim()) {
      found = null;
      return;
    }
    timer = setTimeout(async () => {
      const res = await api<{ people: Person[]; groups: Group[] }>(
        'GET',
        `/api/people?q=${encodeURIComponent(query)}`,
      ).catch(() => ({ people: [], groups: [] }));
      // A slow answer must not replace the answer to a newer search.
      if (mine !== latest) return;
      const taken = new Set(chosen.map(key));
      found = [
        ...(groups ? res.groups : []).map((g): Choice => ({
          type: 'group',
          id: g.id,
          name: g.name,
          detail: t('members_count', { count: g.members }),
        })),
        ...res.people.map((p): Choice => ({ type: 'person', id: p.id, name: p.name, detail: p.email })),
      ].filter((c) => !taken.has(key(c)));
    }, 200);
  }

  function choose(c: Choice) {
    chosen = [...chosen, c];
    query = '';
    found = null;
    latest++;
  }
</script>

<div>
  {#if chosen.length < limit}
    <label class="block">{label}
      <input class="field" type="search" autocomplete="off" placeholder={t('assign_hint')} bind:value={query} oninput={type} />
    </label>
  {:else}
    <p>{label}</p>
  {/if}
  {#if found}
    <ul class="mt-1 max-h-48 overflow-y-auto rounded-md border border-stone-300">
      {#each found as c (key(c))}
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
  {#if chosen.length}
    <ul class="mt-2 flex flex-wrap gap-2">
      {#each chosen as c (key(c))}
        <li class="flex items-center gap-2 rounded-md bg-brand-soft px-2 py-1">
          {c.name}
          <button
            type="button"
            aria-label="{t('remove')}: {c.name}"
            onclick={() => (chosen = chosen.filter((x) => key(x) !== key(c)))}>×</button
          >
        </li>
      {/each}
    </ul>
  {/if}
</div>
