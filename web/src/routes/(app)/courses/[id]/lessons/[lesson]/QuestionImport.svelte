<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { api, ApiError, errorText, type Question } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';

  type Props = {
    path: string;
    /** The questions that the quiz already has. */
    used: number[];
    onsaved: (questions: Question[]) => void;
    onclose: () => void;
  };
  let { path, used, onsaved, onclose }: Props = $props();

  type Result = {
    format: 'sheet' | 'aiken' | 'gift';
    saved: boolean;
    questions: (Question & { row: number })[];
    problems: { row: number; prompt: string; error: string; value: string }[];
  };
  const formats = { sheet: 'Excel, CSV', aiken: 'Aiken', gift: 'GIFT' };
  const shown = 50;
  let file = $state<File>();
  let result = $state.raw<Result>();
  // Questions from the bank can join the quiz too. New ones have no id yet.
  let added = $derived(result?.questions.filter((q) => !used.includes(q.id)) ?? []);
  let known = $derived((result?.questions.length ?? 0) - added.length);
  const action = new Action();

  const send = (preview: boolean) =>
    action.run(async () => {
      const answer = await api<Result>('POST', `${path}/import${preview ? '?preview=1' : ''}`, file);
      if (answer.saved) onsaved(answer.questions.map(({ row: _, ...question }) => question));
      else result = answer;
    });

  function choose(event: Event & { currentTarget: HTMLInputElement }) {
    const input = event.currentTarget;
    if (!input.files?.[0]) return;
    file = input.files[0];
    result = undefined;
    // Choosing the same file again after correcting it must work.
    send(true).finally(() => (input.value = ''));
  }

  function answers(q: Question): { text: string; correct?: boolean }[] {
    switch (q.type) {
      case 'single':
      case 'multiple':
        return q.options!.map((text, i) => ({ text, correct: q.correct!.includes(i) }));
      case 'true_false':
        return [{ text: t(q.correct![0] === 0 ? 'answer_true' : 'answer_false'), correct: true }];
      case 'gap':
        return q.accepted!.map((list) => ({ text: list.join('; '), correct: true }));
      case 'match':
        return q.options!.map((text, i) => ({ text: `${text} = ${q.matches![i]}` }));
      case 'order':
        return q.options!.map((text, i) => ({ text: `${i + 1}. ${text}` }));
    }
  }

  const place = (row: number) => t(result?.format === 'sheet' ? 'import_row' : 'import_line', { row });
</script>

<Dialog title={t('import_questions')} wide {onclose}>
  <p class="mt-4 text-stone-700">{t('import_questions_hint')}</p>
  <p class="mt-1"><a class="link" href="/api/questions/sample">{t('import_questions_sample')}</a></p>
  <label class="button-plain mt-4 cursor-pointer has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-amber-400">
    {t(file ? 'replace_file' : 'choose_file')}
    <input class="sr-only" type="file" accept=".xlsx,.csv,.txt,.gift" disabled={action.busy} onchange={choose} />
  </label>
  {#if file}
    <span class="ml-3 text-sm wrap-anywhere">{file.name}{#if result}&nbsp;· {formats[result.format]}{/if}</span>
  {/if}
  {#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}

  {#if result}
    <div class="mt-4 max-h-[50vh] space-y-4 overflow-y-auto">
      {#if result.problems.length}
        <section>
          <p class="font-semibold text-red-700" role="alert">{t('import_questions_wrong', { count: result.problems.length })}</p>
          <ul class="mt-2 space-y-2 text-sm">
            {#each result.problems.slice(0, shown) as p (p.row)}
              <li class="border-l-4 border-red-700 pl-3 wrap-anywhere">
                <span class="font-semibold">{place(p.row)}</span>{#if p.prompt}: {p.prompt}{/if}
                <span class="block text-red-700">{errorText(new ApiError(0, p.error))}{#if p.value}: {p.value}{/if}</span>
              </li>
            {/each}
            {#if result.problems.length > shown}<li>{t('import_questions_more', { count: result.problems.length - shown })}</li>{/if}
          </ul>
        </section>
      {/if}
      <section>
        <div role="status">
          <p class="font-semibold">{t('import_questions_new', { count: added.length })}</p>
          {#if known}<p class="text-sm text-stone-600">{t('import_questions_used', { count: known })}</p>{/if}
        </div>
        {#if result.format === 'gift'}<p class="text-sm text-stone-600">{t('import_questions_gift')}</p>{/if}
        <ul class="mt-2 divide-y divide-stone-200">
          {#each added.slice(0, shown) as q (q.row)}
            <li class="py-2 wrap-anywhere">
              <p class="whitespace-pre-wrap">{q.prompt}</p>
              <p class="text-sm text-stone-600">{place(q.row)} · {t(`question_${q.type}`)}</p>
              <ul class="mt-1 text-sm">
                {#each answers(q) as a, i (i)}
                  <li class={['flex gap-2', a.correct && 'font-semibold text-brand-dark']}>
                    {#if a.correct !== undefined}<span class="mt-0.5 w-4 shrink-0">{#if a.correct}<Icon name="check" size="size-4" weight={2.6} />{/if}</span>{/if}
                    <span>{a.text}{#if a.correct}{' '}<span class="sr-only">({t('correct_answer')})</span>{/if}</span>
                  </li>
                {/each}
              </ul>
            </li>
          {/each}
          {#if added.length > shown}<li class="py-2 text-sm">{t('import_questions_more', { count: added.length - shown })}</li>{/if}
        </ul>
      </section>
    </div>
  {/if}

  <div class="mt-5 flex justify-end gap-3">
    <button type="button" class="button-plain" onclick={onclose}>{t(result && !added.length ? 'close' : 'cancel')}</button>
    {#if added.length}
      <button type="button" class="button" disabled={action.busy} onclick={() => send(false)}>{t('import_questions_confirm', { count: added.length })}</button>
    {/if}
  </div>
</Dialog>
