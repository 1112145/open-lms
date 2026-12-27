<script lang="ts">
  import { beforeNavigate } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Survey } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';

  type Props = { path: string; survey: Survey; done: boolean; onsent: () => Promise<void> };
  let { path, survey, done, onsent }: Props = $props();

  let answers = $state<Record<number, string[]>>({});
  let sent = false;
  const action = new Action();
  const given = () => Object.fromEntries(Object.entries(answers).filter(([, values]) => values.some((v) => v.trim())));

  beforeNavigate((navigation) => {
    if (sent || !Object.keys(given()).length) return;
    // Closing the tab makes the browser ask in its own words.
    if (navigation.willUnload || !confirm(t('unsaved'))) navigation.cancel();
  });

  function submit(event: SubmitEvent) {
    event.preventDefault();
    void action.run(async () => {
      await api('POST', `${path}/survey`, { anonymous: survey.anonymous, answers: given() });
      sent = true;
      await onsent();
    });
  }

  function toggle(id: number, option: string) {
    const chosen = answers[id] ?? [];
    answers[id] = chosen.includes(option) ? chosen.filter((o) => o !== option) : [...chosen, option];
  }
</script>

{#if done}
  <p class="rounded-md bg-brand-soft p-4 text-brand-dark" role="status">{t('survey_thanks')}</p>
{:else}
  <form class="space-y-6" onsubmit={submit}>
    <p class="text-stone-700">{t(survey.anonymous ? 'survey_anonymous' : 'survey_named')}</p>
    {#each survey.questions as q (q.id)}
      <fieldset class="rounded-lg border border-stone-300 bg-white p-4">
        <legend class="float-left mb-3 w-full font-medium">
          {q.prompt}{#if !q.required}{' '}<span class="font-normal text-stone-600">({t('survey_optional')})</span>{/if}
        </legend>
        <div class="clear-both">
          {#if q.type === 'rating'}
            <div class="max-w-sm">
              <div class="flex gap-2">
                {#each ['1', '2', '3', '4', '5'] as value (value)}
                  <label class="relative flex h-11 grow items-center justify-center rounded-md border border-stone-400 font-medium has-checked:border-brand has-checked:bg-brand has-checked:text-white has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-brand">
                    <input
                      class="sr-only"
                      type="radio"
                      name="q{q.id}"
                      required={q.required}
                      checked={answers[q.id]?.[0] === value}
                      onchange={() => (answers[q.id] = [value])}
                    />{value}
                  </label>
                {/each}
              </div>
              <p class="mt-1 flex justify-between text-sm text-stone-600"><span>{t('survey_lowest')}</span><span>{t('survey_highest')}</span></p>
            </div>
          {:else if q.type === 'text'}
            <textarea
              class="field mt-0"
              rows="3"
              maxlength="5000"
              required={q.required}
              aria-label={q.prompt}
              value={answers[q.id]?.[0] ?? ''}
              oninput={(e) => (answers[q.id] = [e.currentTarget.value])}
            ></textarea>
          {:else}
            <div class="space-y-2">
              {#each q.options as option, i (option)}
                <label class="flex items-start gap-3 rounded-md border border-stone-300 px-3 py-2 has-checked:border-brand has-checked:bg-brand-soft">
                  {#if q.type === 'single'}
                    <input
                      type="radio"
                      name="q{q.id}"
                      class="mt-1 size-4 shrink-0 accent-brand"
                      required={q.required}
                      checked={answers[q.id]?.[0] === option}
                      onchange={() => (answers[q.id] = [option])}
                    />
                  {:else}
                    <input
                      type="checkbox"
                      class="mt-1 size-4 shrink-0 accent-brand"
                      checked={answers[q.id]?.includes(option) ?? false}
                      onchange={() => toggle(q.id, option)}
                      {@attach (box) => box.setCustomValidity(i === 0 && q.required && !answers[q.id]?.length ? t('survey_choose') : '')}
                    />
                  {/if}{option}
                </label>
              {/each}
            </div>
          {/if}
        </div>
      </fieldset>
    {/each}
    {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
    <button class="button" disabled={action.busy}>{t('survey_send')}</button>
  </form>
{/if}
