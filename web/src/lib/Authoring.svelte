<script lang="ts">
  import { goto } from '$app/navigation';
  import { Action } from './action.svelte.ts';
  import { api } from './api.ts';
  import { i18n, t } from './i18n.svelte.ts';
  import { untrack } from 'svelte';

  let { source }: { source?: number } = $props();
  const action = new Action();
  let files = $state<FileList>();
  let locale = $state(untrack(() => source ? (i18n.locale === 'vi' ? 'en' : 'vi') : i18n.locale));

  function submit(event: SubmitEvent) {
    event.preventDefault();
    void action.run(async () => {
      const endpoint = source ? source + '/translate' : 'generate';
      const result = await api<{ id: number }>('POST', '/api/courses/' + endpoint + '?locale=' + locale, files?.[0]);
      await goto('/courses/' + result.id);
    });
  }
</script>

<details class="my-4 max-w-xl rounded-lg border border-stone-300 bg-white p-4">
  <summary class="cursor-pointer font-medium">{t(source ? 'translate_course' : 'ai_create')}</summary>
  <form class="mt-3 space-y-4" onsubmit={submit}>
    <p class="text-sm text-stone-700">{t(source ? 'translate_hint' : 'ai_hint')}</p>
    {#if !source}
      <label class="block">{t('source_doc')}<input type="file" class="field" accept=".txt,.md,.docx,.pptx" required bind:files /></label>
    {/if}
    <label class="block">{t('output_language')}
      <select class="field" bind:value={locale}><option value="vi">Tiếng Việt</option><option value="en">English</option></select>
    </label>
    <button class="button" disabled={action.busy}>{t(action.busy ? 'ai_busy' : 'ai_draft')}</button>
    {#if action.error}<p role="alert" class="text-red-700">{action.error}</p>{/if}
  </form>
</details>
