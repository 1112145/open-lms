<script lang="ts">
  import { untrack } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, blank, type Question, type QuestionType } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';

  type Props = { path: string; question: Question | null; onsaved: (q: Question) => void; onclose: () => void };
  let { path, question, onsaved, onclose }: Props = $props();

  const types: QuestionType[] = ['single', 'multiple', 'true_false', 'gap', 'match', 'order'];
  const start = untrack(() => question);

  // The rows are shared by all types, so that switching the type keeps what has been written.
  type Row = { text: string; right: string; correct: boolean };
  const empty = (): Row => ({ text: '', right: '', correct: false });
  let type = $state<QuestionType>(start?.type ?? 'single');
  let prompt = $state(start?.prompt ?? '');
  let rows = $state<Row[]>(
    start?.options?.map((text, i) => ({
      text,
      right: start.matches?.[i] ?? '',
      correct: start.correct?.includes(i) ?? false,
    })) ?? [empty(), empty(), empty()],
  );
  let truth = $state(start?.type === 'true_false' ? start.correct![0]! : 0);
  let accepted = $state<string[]>(start?.accepted?.map((a) => a.join('; ')) ?? []);
  let gaps = $derived(prompt.split(blank).length - 1);
  const action = new Action();

  function body() {
    const used = rows.filter((r) => r.text.trim() || (type === 'match' && r.right.trim()));
    const options = used.map((r) => r.text);
    switch (type) {
      case 'single':
      case 'multiple':
        return { type, prompt, options, correct: used.flatMap((r, i) => (r.correct ? [i] : [])) };
      case 'true_false':
        return { type, prompt, correct: [truth] };
      case 'gap':
        return {
          type,
          prompt,
          accepted: Array.from({ length: gaps }, (_, i) => (accepted[i] ?? '').split(';').filter((a) => a.trim())),
        };
      case 'match':
        return { type, prompt, options, matches: used.map((r) => r.right) };
      case 'order':
        return { type, prompt, options };
    }
  }

  function submit(event: SubmitEvent) {
    event.preventDefault();
    action.run(async () => {
      const content = body();
      if (question) {
        await api('PUT', `${path}/${question.id}`, content);
        onsaved({ id: question.id, ...content });
      } else {
        const { id } = await api<{ id: number }>('POST', path, content);
        onsaved({ id, ...content });
      }
    });
  }

  function mark(index: number) {
    rows.forEach((r, i) => (r.correct = i === index));
  }
</script>

<Dialog title={t(question ? 'edit_question' : 'new_question')} {onclose}>
  <form class="mt-5 space-y-4" onsubmit={submit}>
    <label class="block">{t('question_type')}
      <select class="field" bind:value={type}>
        {#each types as value (value)}<option {value}>{t(`question_${value}`)}</option>{/each}
      </select>
    </label>
    <label class="block">{t('question')}
      <textarea class="field" rows="3" maxlength="5000" required aria-describedby={type === 'gap' ? 'gap-hint' : undefined} bind:value={prompt}></textarea>
    </label>

    {#if type === 'true_false'}
      <div class="flex gap-6">
        <label class="flex items-center gap-2"><input type="radio" name="truth" class="accent-brand" value={0} bind:group={truth} />{t('answer_true')}</label>
        <label class="flex items-center gap-2"><input type="radio" name="truth" class="accent-brand" value={1} bind:group={truth} />{t('answer_false')}</label>
      </div>
    {:else if type === 'gap'}
      <p id="gap-hint" class="text-sm text-stone-600">{t('gap_hint')}</p>
      {#each { length: gaps }, i (i)}
        <label class="block">{t('gap_answers', { number: i + 1 })}<input class="field" required bind:value={accepted[i]} /></label>
      {/each}
    {:else}
      {#if type !== 'match'}<p class="text-sm text-stone-600">{t(type === 'order' ? 'order_hint' : 'options_hint')}</p>{/if}
      <div class="space-y-2">
        {#each rows as row, i (row)}
          {const number = $derived(i + 1)}
          <div class="flex items-center gap-2">
            {#if type === 'single'}
              <input type="radio" name="correct" class="size-4 accent-brand" aria-label={t('option_correct', { number })} checked={row.correct} onchange={() => mark(i)} />
            {:else if type === 'multiple'}
              <input type="checkbox" class="size-4 accent-brand" aria-label={t('option_correct', { number })} bind:checked={row.correct} />
            {/if}
            <input
              class="field mt-0 min-w-0"
              maxlength="1000"
              aria-label={t(type === 'match' ? 'pair_left' : type === 'order' ? 'order_item' : 'option', { number })}
              bind:value={row.text}
            />
            {#if type === 'match'}
              <input class="field mt-0 min-w-0" maxlength="1000" aria-label={t('pair_right', { number })} bind:value={row.right} />
            {/if}
            <button type="button" class="button-icon text-red-700" aria-label="{t('remove')}: {number}" disabled={rows.length <= 2} onclick={() => rows.splice(i, 1)}><Icon name="close" /></button>
          </div>
        {/each}
      </div>
      {#if rows.length < 20}
        <button type="button" class="link" onclick={() => rows.push(empty())}>+ {t('add_option')}</button>
      {/if}
    {/if}

    {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
    <div class="flex justify-end gap-3">
      <button type="button" class="button-plain" onclick={onclose}>{t('cancel')}</button>
      <button class="button" disabled={action.busy}>{t(question ? 'save' : 'add')}</button>
    </div>
  </form>
</Dialog>
