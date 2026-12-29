<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { api, errorText, ApiError } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import { en, type MessageKey } from '#lib/messages.ts';

  let { onclose, onsaved }: { onclose: () => void; onsaved: () => Promise<void> } = $props();

  type Result = {
    new: number;
    existing: number;
    managers: number;
    saved: boolean;
    problems: { row: number; error: string; value: string }[];
  };
  const shown = 20;
  let file = $state<File>();
  let result = $state<Result>();
  const action = new Action();

  const send = (preview: boolean) =>
    action.run(async () => {
      result = undefined;
      result = await api<Result>('POST', `/api/users/import${preview ? '?preview=1' : ''}`, file);
      if (result.saved) await onsaved();
    });

  function choose(event: Event & { currentTarget: HTMLInputElement }) {
    const input = event.currentTarget;
    file = input.files?.[0];
    // Choosing the same file again after correcting it must work.
    if (file) send(true).finally(() => (input.value = ''));
  }

  const reason = (code: string) => (code in en ? t(code as MessageKey) : errorText(new ApiError(0, code)));
</script>

<Dialog title={t('import_title')} {onclose}>
  {#if result?.saved}
    <div class="mt-4" role="status">
      {#if result.new}<p>{t('import_done', { count: result.new })}</p>{/if}
      {#if result.managers}<p>{t('import_managers_done', { count: result.managers })}</p>{/if}
    </div>
  {:else}
    <p class="mt-4 text-stone-700">{t('import_hint')}</p>
    <p class="mt-2 rounded-xl bg-stone-100 p-2 text-sm font-semibold">{t('import_columns')}</p>
    <label class="button-plain mt-4 inline-block cursor-pointer has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-amber-400">
      {t(file ? 'replace_file' : 'choose_file')}
      <input class="sr-only" type="file" accept=".xlsx,.csv" disabled={action.busy} onchange={choose} />
    </label>
    {#if file}<span class="ml-3 text-sm break-all">{file.name}</span>{/if}
    {#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
    {#if result?.problems.length}
      <p class="mt-4 text-red-700" role="alert">{t('import_fix')}</p>
      <ul class="mt-2 max-h-60 space-y-1 overflow-y-auto text-sm">
        {#each result.problems.slice(0, shown) as p, i (i)}
          <li>
            {#if p.row}<span class="font-semibold">{t('import_row', { row: p.row })}:</span>{/if}
            {reason(p.error)}{p.value ? ` (${p.value})` : ''}
          </li>
        {/each}
        {#if result.problems.length > shown}<li>{t('import_more', { count: result.problems.length - shown })}</li>{/if}
      </ul>
    {:else if result}
      <div class="mt-4" role="status">
        <p class="font-semibold">{t('import_new', { count: result.new })}</p>
        {#if result.managers}<p class="font-semibold">{t('import_managers', { count: result.managers })}</p>{/if}
        {#if result.existing > result.managers}
          <p class="text-sm text-stone-600">{t('import_existing', { count: result.existing - result.managers })}</p>
        {/if}
      </div>
    {/if}
  {/if}
  <div class="mt-5 flex justify-end gap-3">
    <button class="button-plain" onclick={onclose}>{t(result?.saved ? 'close' : 'cancel')}</button>
    {#if result && !result.saved && !result.problems.length && result.new + result.managers > 0}
      <button class="button" disabled={action.busy} onclick={() => send(false)}>{t(result.new ? 'import_confirm' : 'save')}</button>
    {/if}
  </div>
</Dialog>
