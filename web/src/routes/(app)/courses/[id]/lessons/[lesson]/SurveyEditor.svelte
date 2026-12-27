<script lang="ts">
  import type { Survey, SurveyQuestion, SurveyType } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';

  let { survey = $bindable() }: { survey: Survey } = $props();

  const types: SurveyType[] = ['rating', 'single', 'multiple', 'text'];

  const add = (type: SurveyType, prompt = '', required = true) =>
    survey.questions.push({ id: 0, type, prompt, options: [], required });

  function addUsual() {
    add('rating', t('survey_usual_useful'));
    add('rating', t('survey_usual_clear'));
    add('text', t('survey_usual_improve'), false);
  }

  function move(index: number, by: number) {
    survey.questions.splice(index + by, 0, ...survey.questions.splice(index, 1));
  }

  const hasOptions = (q: SurveyQuestion) => q.type === 'single' || q.type === 'multiple';
  const filled = (q: SurveyQuestion) => q.options.filter((o) => o.trim()).length;
</script>

<section class="space-y-4">
  <h2 class="text-lg font-semibold">{t('quiz_questions')}</h2>
  <label class="flex items-start gap-2">
    <input type="checkbox" class="mt-1 size-4 shrink-0 accent-brand" bind:checked={survey.anonymous} />{t('survey_make_anonymous')}
  </label>
  <ol class="space-y-4">
    {#each survey.questions as q, i (q)}
      {const number = $derived(i + 1)}
      <li class="space-y-3 rounded-lg border border-stone-300 bg-white p-4">
        <div class="flex items-center gap-2">
          <span class="grow font-semibold">{number}.</span>
          <button type="button" class="px-2 py-1 disabled:opacity-30" aria-label="{t('move_up')}: {number}" disabled={i === 0} onclick={() => move(i, -1)}>↑</button>
          <button type="button" class="px-2 py-1 disabled:opacity-30" aria-label="{t('move_down')}: {number}" disabled={i === survey.questions.length - 1} onclick={() => move(i, 1)}>↓</button>
          <button type="button" class="px-2 text-red-700" aria-label="{t('remove')}: {number}" onclick={() => survey.questions.splice(i, 1)}>×</button>
        </div>
        <label class="block">{t('question')}<input class="field" form="lesson" maxlength="1000" required bind:value={q.prompt} /></label>
        <label class="block">{t('question_type')}
          <select class="field" bind:value={q.type}>
            {#each types as type (type)}<option value={type}>{t(`survey_${type}`)}</option>{/each}
          </select>
        </label>
        {#if hasOptions(q)}
          <label class="block">{t('survey_options')}
            <textarea
              class="field"
              form="lesson"
              rows="4"
              value={q.options.join('\n')}
              oninput={(e) => (q.options = e.currentTarget.value.split('\n'))}
              {@attach (area) => area.setCustomValidity(filled(q) < 2 ? t('survey_two_options') : '')}
            ></textarea>
          </label>
        {/if}
        <label class="flex items-center gap-2">
          <input type="checkbox" class="size-4 accent-brand" bind:checked={q.required} />{t('survey_required')}
        </label>
      </li>
    {:else}
      <li class="rounded-lg border border-stone-300 bg-white px-4 py-6 text-center text-stone-600">{t('survey_no_questions')}</li>
    {/each}
  </ol>
  <div class="flex flex-wrap gap-3">
    <button type="button" class="button-plain" disabled={survey.questions.length >= 50} onclick={() => add('rating')}>{t('new_question')}</button>
    {#if !survey.questions.length}
      <button type="button" class="button-plain" onclick={addUsual}>{t('survey_usual')}</button>
    {/if}
  </div>
</section>
