<script lang="ts" generics="T">
  import { errorText } from './api.ts';
  import { t } from './i18n.svelte.ts';

  type Props = { query: string; search: (query: string) => Promise<T>; onresult: (result: T) => void };
  let { query = $bindable(), search, onresult }: Props = $props();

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

<input
  class="field mt-6 max-w-sm"
  type="search"
  aria-label={t('search')}
  placeholder={t('search')}
  bind:value={query}
  oninput={type}
/>
{#if error}<p class="mt-2 text-red-700" role="alert">{error}</p>{/if}
