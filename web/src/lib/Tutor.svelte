<script lang="ts">
  import { Action } from './action.svelte.ts';
  import { api, type CourseRef } from './api.ts';
  import { t } from './i18n.svelte.ts';

  let { path, course }: { path: string; course: number } = $props();
  const action = new Action();
  let question = $state('');
  let result = $state<{ answer: string; quote: string; lesson: CourseRef }>();
  function ask(event: SubmitEvent) {
    event.preventDefault();
    void action.run(async () => {
      result = undefined;
      result = await api('POST', path + '/tutor', { question });
    });
  }
</script>

<details class="mt-6 rounded-lg border border-stone-300 bg-white p-4">
  <summary class="cursor-pointer font-medium">{t('ai_tutor')}</summary>
  <form class="mt-3 space-y-3" onsubmit={ask}>
    <p class="text-sm text-stone-600">{t('ai_tutor_hint')}</p>
    <label class="block">{t('question')}<textarea required class="field" rows="2" maxlength="750" bind:value={question}></textarea></label>
    <button class="button-plain" disabled={action.busy}>{t(action.busy ? 'ai_busy' : 'ask_tutor')}</button>
    {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
    {#if result?.answer}
      <p class="wrap-anywhere whitespace-pre-line">{result.answer}</p>
      <blockquote class="border-l-2 border-brand pl-3 text-stone-700">{result.quote}</blockquote>
      <a class="link" href="/learn/{course}/{result.lesson.id}#lesson-text">{result.lesson.title}</a>
    {:else if result}<p>{t('ai_no_answer')}</p>{/if}
  </form>
</details>
