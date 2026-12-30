<script lang="ts">
  import { t } from './i18n.svelte.ts';

  let { label, value }: { label: string; value: string } = $props();

  let input: HTMLInputElement;
  let copied = $state('');
  let done = $derived(copied === value);

  async function copy() {
    input.select();
    try {
      await navigator.clipboard.writeText(value);
      copied = value;
    } catch {
      // Browsers allow this only over HTTPS. The text is selected now, so Ctrl+C copies it.
    }
  }
</script>

<div>
  <label class="block">{label}
    <input class="field font-mono text-sm" readonly {value} bind:this={input} onclick={() => input.select()} />
  </label>
  <button type="button" class="link mt-1 min-h-10" aria-label="{t(done ? 'copied' : 'copy')}: {label}" onclick={copy}>{t(done ? 'copied' : 'copy')}</button>
</div>
