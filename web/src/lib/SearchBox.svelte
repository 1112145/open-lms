<script lang="ts" generics="T">
  import { errorText } from './api.ts';
  import Icon from './Icon.svelte';

  type Props = { label: string; /** Without a border, for a card. */ filled?: boolean; query: string; search: (query: string) => Promise<T>; onresult: (result: T) => void };
  let { label, filled = false, query = $bindable(), search, onresult }: Props = $props();

  let error = $state('');
  let latest = 0;
  let timer: ReturnType<typeof setTimeout>;

  function type() {
    clearTimeout(timer);
    const mine = ++latest;
    timer = setTimeout(async () => {
      try {
        const result = await search(query);
        // A slow answer must not replace the answer to a newer search.
        if (mine === latest) onresult(result);
        error = '';
      } catch (err) {
        error = errorText(err);
      }
    }, 200);
  }
</script>

<div class="w-full sm:max-w-[340px]">
  <div class="relative">
    <span class="pointer-events-none absolute inset-y-0 left-4 flex items-center text-stone-600"><Icon name="search" /></span>
    <input class="field mt-0 pl-11 {filled ? 'border-stone-100 bg-stone-100' : ''}" type="search" aria-label={label} placeholder={label} bind:value={query} oninput={type} />
  </div>
  {#if error}<p class="mt-2 text-red-700" role="alert">{error}</p>{/if}
</div>
