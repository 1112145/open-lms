<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, ApiError, blank, type Answer, type Attempt } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';

  let { attempt, onfinish }: { attempt: Attempt; onfinish: (result: Attempt) => void } = $props();

  const path = untrack(() => `/api/my/attempts/${attempt.id}`);
  let answers = $state(
    untrack(() =>
      attempt.questions.map((_, i): Answer => attempt.answers[i] ?? { choices: null, texts: null }),
    ),
  );
  const action = new Action();

  // Answers are saved shortly after each change, one request at a time.
  let saving = $state<'saved' | 'waiting' | 'failed'>('saved');
  let timer: ReturnType<typeof setTimeout>;
  let version = 0;
  let sending = false;
  let over = false;

  function changed() {
    version++;
    saving = 'waiting';
    clearTimeout(timer);
    timer = setTimeout(save, 800);
  }

  async function save() {
    clearTimeout(timer);
    if (over || saving === 'saved') return;
    if (sending) {
      timer = setTimeout(save, 800);
      return;
    }
    sending = true;
    const sent = version;
    try {
      await api('PUT', path, { answers });
      if (sent === version) saving = 'saved';
      else timer = setTimeout(save, 800);
    } catch (err) {
      if (over) return;
      if (err instanceof ApiError && err.code === 'attempt_over') {
        over = true;
        await action.run(async () => onfinish(await api<Attempt>('GET', path)));
        return;
      }
      saving = 'failed';
      timer = setTimeout(save, 5000);
    } finally {
      sending = false;
    }
  }

  let deadline = untrack(() => (attempt.seconds_left === null ? null : Date.now() + attempt.seconds_left * 1000));
  let secondsLeft = $state(untrack(() => attempt.seconds_left));
  let clock = $derived(
    secondsLeft === null ? '' : `${Math.floor(secondsLeft / 60)}:${String(secondsLeft % 60).padStart(2, '0')}`,
  );

  onMount(() => {
    const hidden = () => void (document.hidden && save());
    document.addEventListener('visibilitychange', hidden);
    const tick = setInterval(() => {
      if (deadline === null) return;
      secondsLeft = Math.max(0, Math.ceil((deadline - Date.now()) / 1000));
      if (secondsLeft === 0) submit();
    }, 500);
    return () => {
      document.removeEventListener('visibilitychange', hidden);
      clearInterval(tick);
      void save();
      clearTimeout(timer);
      over = true;
    };
  });

  const submit = () =>
    action.run(async () => {
      if (over) return;
      const result = await api<Attempt>('POST', `${path}/submit`, { answers });
      over = true;
      clearTimeout(timer);
      onfinish(result);
    });

  function answered(answer: Answer, i: number): boolean {
    const q = attempt.questions[i]!;
    if (q.type === 'gap') return gaps(q.prompt).every((_, g) => answer.texts?.[g]?.trim());
    if (q.type === 'match') return q.options.every((_, o) => (answer.choices?.[o] ?? -1) >= 0);
    return !!answer.choices?.length;
  }

  function confirmSubmit(event: SubmitEvent) {
    event.preventDefault();
    const count = answers.filter((a, i) => !answered(a, i)).length;
    if (count === 0 || confirm(t('quiz_unanswered', { count }))) submit();
  }

  const gaps = (prompt: string) => prompt.split(blank).slice(1);

  function choose(i: number, choices: number[]) {
    answers[i]!.choices = choices;
    changed();
  }

  function toggle(i: number, option: number) {
    const chosen = answers[i]!.choices ?? [];
    choose(i, chosen.includes(option) ? chosen.filter((c) => c !== option) : [...chosen, option]);
  }

  function match(i: number, option: number, right: number) {
    choose(
      i,
      attempt.questions[i]!.options.map((_, o) => (o === option ? right : (answers[i]!.choices?.[o] ?? -1))),
    );
  }

  function write(i: number, gap: number, text: string) {
    const count = gaps(attempt.questions[i]!.prompt).length;
    answers[i]!.texts = Array.from({ length: count }, (_, g) => (g === gap ? text : (answers[i]!.texts?.[g] ?? '')));
    changed();
  }

  /** The items in the order chosen so far. */
  const order = (i: number) => answers[i]!.choices ?? attempt.questions[i]!.options.map((_, o) => o);

  function move(i: number, from: number, by: number) {
    const list = [...order(i)];
    list.splice(from + by, 0, ...list.splice(from, 1));
    choose(i, list);
  }
</script>

{#snippet choice(i: number, option: number, text: string, type: 'radio' | 'checkbox')}
  <label class="flex items-start gap-3 rounded-md border border-stone-300 px-3 py-2 has-checked:border-brand has-checked:bg-brand-soft">
    <input
      {type}
      name="q{i}"
      class="mt-1 size-4 shrink-0 accent-brand"
      checked={answers[i]!.choices?.includes(option) ?? false}
      onchange={() => (type === 'radio' ? choose(i, [option]) : toggle(i, option))}
    />{text}
  </label>
{/snippet}

<form class="space-y-6" onsubmit={confirmSubmit}>
  <div class="sticky top-0 z-10 -mx-1 flex flex-wrap justify-between gap-x-6 border-b border-stone-300 bg-stone-50 px-1 py-2 text-sm">
    {#if secondsLeft !== null}
      <span role="timer" class="font-semibold {secondsLeft < 60 ? 'text-red-700' : ''}">{t('quiz_time_left', { time: clock })}</span>
    {/if}
    <span class={saving === 'failed' ? 'text-red-700' : 'text-stone-600'} role={saving === 'failed' ? 'alert' : undefined}>
      {t(saving === 'failed' ? 'quiz_not_saved' : saving === 'waiting' ? 'quiz_saving' : 'quiz_all_saved')}
    </span>
  </div>

  {#each attempt.questions as q, i (i)}
    <fieldset class="rounded-lg border border-stone-300 bg-white p-4">
      <legend class="float-left mb-3 w-full">
        <span class="block text-sm text-stone-600">{t('quiz_number', { number: i + 1, total: attempt.questions.length })}</span>
        {#if q.type !== 'gap'}<span class="mt-1 block font-medium whitespace-pre-wrap">{q.prompt}</span>{/if}
      </legend>
      <div class="clear-both space-y-2">
        {#if q.type === 'single' || q.type === 'multiple'}
          {#each q.options as option, o (o)}{@render choice(i, o, option, q.type === 'single' ? 'radio' : 'checkbox')}{/each}
        {:else if q.type === 'true_false'}
          {@render choice(i, 0, t('answer_true'), 'radio')}
          {@render choice(i, 1, t('answer_false'), 'radio')}
        {:else if q.type === 'gap'}
          <p class="leading-10 whitespace-pre-wrap">{#each q.prompt.split(blank) as part, g (g)}{#if g > 0}<input
                  class="mx-1 w-40 max-w-full rounded-md border border-stone-400 px-2 py-1 leading-normal"
                  aria-label={t('quiz_gap', { number: g })}
                  maxlength="1000"
                  autocomplete="off"
                  value={answers[i]!.texts?.[g - 1] ?? ''}
                  oninput={(e) => write(i, g - 1, e.currentTarget.value)}
                />{/if}{part}{/each}</p>
        {:else if q.type === 'match'}
          {#each q.options as option, o (o)}
            <label class="grid items-center gap-x-4 gap-y-1 sm:grid-cols-2">
              <span>{option}</span>
              <select class="field mt-0" value={answers[i]!.choices?.[o] ?? -1} onchange={(e) => match(i, o, Number(e.currentTarget.value))}>
                <option value={-1}>{t('quiz_choose')}</option>
                {#each q.matches as right, m (m)}<option value={m}>{right}</option>{/each}
              </select>
            </label>
          {/each}
        {:else}
          <ol class="space-y-2">
            {#each order(i) as option, place (option)}
              {const name = $derived(q.options[option])}
              <li class="flex items-center gap-2 rounded-md border border-stone-300 px-3 py-1.5">
                <span class="grow">{place + 1}. {name}</span>
                <button type="button" class="px-2 py-1 disabled:opacity-30" aria-label="{t('move_up')}: {name}" disabled={place === 0} onclick={() => move(i, place, -1)}>↑</button>
                <button type="button" class="px-2 py-1 disabled:opacity-30" aria-label="{t('move_down')}: {name}" disabled={place === q.options.length - 1} onclick={() => move(i, place, 1)}>↓</button>
              </li>
            {/each}
          </ol>
        {/if}
      </div>
    </fieldset>
  {/each}

  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <button class="button" disabled={action.busy}>{t('quiz_submit')}</button>
</form>
