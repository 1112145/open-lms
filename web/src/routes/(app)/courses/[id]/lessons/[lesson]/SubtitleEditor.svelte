<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { upload, type Subtitles } from '#lib/api.ts';
  import { i18n, languageName, t } from '#lib/i18n.svelte.ts';

  let { subtitles = $bindable() }: { subtitles: Subtitles[] } = $props();

  const common = 'ar de en es fr hi id it ja km ko lo ms my nl pl pt ru th tl tr uk vi zh'.split(' ');
  let languages = $derived(
    [...new Set([...common, ...subtitles.map((s) => s.language)])]
      .map((code) => ({ code, name: languageName(code) }))
      .sort((a, b) => a.name.localeCompare(b.name, i18n.locale)),
  );
  const isFree = (code: string) => !subtitles.some((s) => s.language === code);
  const action = new Action();

  function add(event: Event & { currentTarget: HTMLInputElement }) {
    const input = event.currentTarget;
    const file = input.files?.[0];
    if (!file) return;
    action
      .run(async () => {
        const { id, name } = await upload(file, () => {});
        // Names often end like video.vi.srt.
        const named = name.toLowerCase().match(/[^a-z]([a-z]{2})\.\w+$/)?.[1] ?? '';
        const language = [named, i18n.locale, 'en', ...common].find((code) => common.includes(code) && isFree(code))!;
        subtitles = [...subtitles, { language, file_id: id, name }];
      })
      .finally(() => (input.value = ''));
  }
</script>

<fieldset class="space-y-2">
  <legend class="font-semibold">{t('subtitles')}</legend>
  {#each subtitles as text (text.file_id)}
    <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
      <select class="field mt-0 w-auto" aria-label={t('language_of', { name: text.name })} bind:value={text.language}>
        {#each languages as { code, name } (code)}
          <option value={code} disabled={code !== text.language && !isFree(code)}>{name}</option>
        {/each}
      </select>
      <a class="link wrap-anywhere" href="/api/files/{text.file_id}" target="_blank">{text.name}</a>
      <button class="link" type="button" onclick={() => (subtitles = subtitles.filter((s) => s !== text))}>
        {t('remove')}<span class="sr-only">: {text.name}</span>
      </button>
    </div>
  {/each}
  {#if subtitles.length < 20}
    <label class="button-plain cursor-pointer has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-amber-400">
      {t('add_subtitles')}
      <input class="sr-only" type="file" accept=".srt,.vtt" disabled={action.busy} onchange={add} />
    </label>
  {/if}
  <p class="text-sm text-stone-600">{t('subtitles_hint')}</p>
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
</fieldset>
