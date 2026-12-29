<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Question, type QuizSettings } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import type { MessageKey } from '#lib/messages.ts';
  import QuestionForm from './QuestionForm.svelte';
  import QuestionImport from './QuestionImport.svelte';

  let { courseId, quiz = $bindable() }: { courseId: number; quiz: QuizSettings } = $props();

  // A bank can have thousands of questions, which are replaced and never changed in place.
  let bank = $state.raw<Question[]>([]);
  let editing = $state.raw<Question | 'new' | null>(null);
  let picking = $state(false);
  let importing = $state(false);
  // Saving the lesson replaces the quiz, and then nobody has to be reminded to save.
  let imported = $derived(quiz && 0);
  const action = new Action();
  let path = $derived(`/api/courses/${courseId}/questions`);

  let byId = $derived(new Map(bank.map((q) => [q.id, q])));
  let used = $derived(new Set(quiz.question_ids));
  let chosen = $derived(quiz.question_ids.flatMap((id) => byId.get(id) ?? []));
  let others = $derived(bank.filter((q) => !used.has(q.id)));

  onMount(() => {
    action.run(async () => {
      bank = (await api<{ questions: Question[] }>('GET', path)).questions;
    });
  });

  function saved(question: Question) {
    if (bank.some((q) => q.id === question.id)) {
      bank = bank.map((q) => (q.id === question.id ? question : q));
    } else {
      bank = [...bank, question];
      quiz.question_ids = [...quiz.question_ids, question.id];
    }
    editing = null;
  }

  function added(questions: Question[]) {
    const fresh = questions.filter((q) => !used.has(q.id));
    bank = [...bank, ...questions.filter((q) => !byId.has(q.id))];
    quiz.question_ids = [...quiz.question_ids, ...fresh.map((q) => q.id)];
    imported = fresh.length;
    importing = false;
  }

  function move(index: number, by: number) {
    const ids = [...quiz.question_ids];
    ids.splice(index + by, 0, ...ids.splice(index, 1));
    quiz.question_ids = ids;
  }

  function remove(question: Question) {
    if (!confirm(t('confirm_delete', { name: question.prompt }))) return;
    action.run(async () => {
      await api('DELETE', `${path}/${question.id}`);
      bank = bank.filter((q) => q.id !== question.id);
    });
  }

  const limits: [key: 'time_limit' | 'max_attempts' | 'draw', label: MessageKey, none: MessageKey, max: number][] = [
    ['time_limit', 'time_limit', 'no_limit', 1440],
    ['max_attempts', 'max_attempts', 'no_limit', 100],
    ['draw', 'draw', 'draw_all', 500],
  ];
</script>

<section class="space-y-3">
  <h2 class="text-lg font-bold">{t('quiz_questions')}</h2>
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <ol class="box max-h-[70vh] divide-y divide-stone-200 overflow-y-auto">
    {#each chosen as q, i (q.id)}
      <li class="flex items-center gap-2 px-4 py-2">
        <div class="min-w-0 grow">
          <span class="block truncate">{i + 1}. {q.prompt}</span>
          <span class="block text-sm text-stone-600">{t(`question_${q.type}`)}</span>
        </div>
        <button type="button" class="button-icon" aria-label="{t('move_up')}: {q.prompt}" disabled={i === 0} onclick={() => move(i, -1)}><Icon name="up" /></button>
        <button type="button" class="button-icon" aria-label="{t('move_down')}: {q.prompt}" disabled={i === chosen.length - 1} onclick={() => move(i, 1)}><Icon name="down" /></button>
        <button type="button" class="link" aria-label="{t('edit')}: {q.prompt}" onclick={() => (editing = q)}>{t('edit')}</button>
        <button type="button" class="link" aria-label="{t('remove')}: {q.prompt}" onclick={() => (quiz.question_ids = quiz.question_ids.filter((id) => id !== q.id))}>{t('remove')}</button>
      </li>
    {:else}
      <li class="px-4 py-6 text-center text-stone-600">{t('quiz_no_questions')}</li>
    {/each}
  </ol>
  <div class="flex flex-wrap gap-3">
    <button type="button" class="button-plain" onclick={() => (editing = 'new')}>{t('new_question')}</button>
    <button type="button" class="button-plain" onclick={() => (importing = true)}>{t('import_questions')}</button>
    {#if bank.length}
      <button type="button" class="button-plain" onclick={() => (picking = true)}>{t('from_bank')}</button>
    {/if}
  </div>
  {#if imported}<p class="text-brand-dark" role="status">{t('import_questions_done', { count: imported })}</p>{/if}
</section>

<section class="space-y-4">
  <h2 class="text-lg font-bold">{t('quiz_settings')}</h2>
  <div class="grid gap-4 sm:grid-cols-2">
    <label class="block">{t('pass_score')}
      <input class="field" form="lesson" type="number" min="0" max="100" required bind:value={quiz.pass_score} />
    </label>
    {#each limits as [key, label, none, max] (key)}
      <label class="block">{t(label)}
        <input
          class="field"
          form="lesson"
          type="number"
          min="1"
          {max}
          placeholder={t(none)}
          value={quiz[key] || ''}
          oninput={(e) => (quiz[key] = Number(e.currentTarget.value))}
        />
      </label>
    {/each}
  </div>
  <label class="flex items-center gap-2">
    <input type="checkbox" class="size-4 accent-brand" bind:checked={quiz.shuffle} />{t('shuffle')}
  </label>
  <label class="flex items-center gap-2">
    <input type="checkbox" class="size-4 accent-brand" bind:checked={quiz.show_answers} />{t('show_answers')}
  </label>
</section>

{#if editing}
  <QuestionForm {path} question={editing === 'new' ? null : editing} onsaved={saved} onclose={() => (editing = null)} />
{/if}

{#if importing}
  <QuestionImport {path} used={quiz.question_ids} onsaved={added} onclose={() => (importing = false)} />
{/if}

{#if picking}
  <Dialog title={t('from_bank')} onclose={() => (picking = false)}>
    <p class="mt-3 text-sm text-stone-600">{t('bank_hint')}</p>
    {#if action.error}<p class="mt-3 text-red-700" role="alert">{action.error}</p>{/if}
    <ul class="mt-3 max-h-[50vh] divide-y divide-stone-200 overflow-y-auto">
      {#each others as q (q.id)}
        <li class="flex items-center gap-3 py-2">
          <span class="min-w-0 grow">
            <span class="line-clamp-2">{q.prompt}</span>
            <span class="block text-sm text-stone-600">{t(`question_${q.type}`)}</span>
          </span>
          <button type="button" class="link" aria-label="{t('add')}: {q.prompt}" onclick={() => (quiz.question_ids = [...quiz.question_ids, q.id])}>{t('add')}</button>
          <button type="button" class="button-icon text-red-700" aria-label="{t('delete')}: {q.prompt}" disabled={action.busy} onclick={() => remove(q)}><Icon name="trash" /></button>
        </li>
      {:else}
        <li class="py-4 text-stone-600">{t('bank_empty')}</li>
      {/each}
    </ul>
    <div class="mt-5 flex justify-end">
      <button type="button" class="button" onclick={() => (picking = false)}>{t('close')}</button>
    </div>
  </Dialog>
{/if}
