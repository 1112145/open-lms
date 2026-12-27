<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type SurveyResult } from '#lib/api.ts';
  import { formatDate, i18n, t } from '#lib/i18n.svelte.ts';

  let { courseId }: { courseId: number } = $props();

  let surveys = $state.raw<SurveyResult[]>();
  const action = new Action();
  let path = $derived(`/api/courses/${courseId}/surveys`);
  onMount(() => {
    void action.run(async () => {
      surveys = (await api<{ surveys: SurveyResult[] }>('GET', path)).surveys;
    });
  });

  const average = (value: number) =>
    value.toLocaleString(i18n.locale === 'vi' ? 'vi-VN' : 'en-GB', { minimumFractionDigits: 1, maximumFractionDigits: 1 });
</script>

{#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
{#each surveys as s (s.lesson_id)}
  <section class="mb-10">
    <div class="flex flex-wrap items-baseline gap-x-5 gap-y-1">
      <h2 class="text-lg font-semibold">{s.title}</h2>
      <span class="text-stone-600">{t('survey_responses', { count: s.responses })}</span>
      {#if s.responses}
        <span class="flex gap-5 sm:ml-auto">
          <a class="link" href="{path}/{s.lesson_id}/export?format=xlsx" download>{t('export_excel')}</a>
          <a class="link" href="{path}/{s.lesson_id}/export?format=csv" download>{t('export_csv')}</a>
        </span>
      {/if}
    </div>
    {#if s.responses}
      <ol class="mt-4 space-y-4">
        {#each s.questions as q (q.id)}
          <li class="rounded-lg border border-stone-300 bg-white px-5 py-4">
            <h3 class="font-medium">{q.prompt}</h3>
            <p class="text-sm text-stone-600">{t(`survey_${q.type}`)} · {t('survey_responses', { count: q.answered })}</p>
            {#if q.average !== null}
              <p class="mt-2"><span class="text-2xl font-semibold">{average(q.average)}</span> <span class="text-stone-600">/ 5</span></p>
            {/if}
            {#if q.counts.length}
              {const rating = $derived(q.type === 'rating')}
              <dl class="mt-3 space-y-2">
                {#each q.counts as { value, count } (value)}
                  {const percent = $derived(q.answered ? Math.round((100 * count) / q.answered) : 0)}
                  <!-- Long texts get a line of their own on phones. -->
                  <div class="grid items-center gap-x-4 {rating ? 'grid-cols-[1rem_minmax(0,1fr)_5rem]' : 'grid-cols-[minmax(0,1fr)_auto] sm:grid-cols-[14rem_minmax(0,1fr)_5rem]'}">
                    <dt class="min-w-0 break-words">{value}</dt>
                    <dd class="text-right whitespace-nowrap {rating ? 'order-last' : 'sm:order-last'}">{count} <span class="text-stone-600">({percent}%)</span></dd>
                    <dd class="h-2 overflow-hidden rounded-full bg-stone-200 {rating ? '' : 'col-span-2 mt-1 sm:col-span-1 sm:mt-0'}" aria-hidden="true">
                      <div class="h-full rounded-r bg-brand" style:width="{percent}%"></div>
                    </dd>
                  </div>
                {/each}
              </dl>
            {/if}
            {#if q.texts.length}
              <ul class="mt-3 divide-y divide-stone-200">
                {#each q.texts as a, i (i)}
                  <li class="py-2">
                    <p class="break-words whitespace-pre-wrap">{a.text}</p>
                    {#if a.name && a.submitted_at}<p class="text-sm text-stone-600">{a.name} · {formatDate(a.submitted_at)}</p>{/if}
                  </li>
                {/each}
              </ul>
              {#if q.texts.length < q.answered}
                <p class="mt-2 text-sm text-stone-600">{t('survey_more', { shown: q.texts.length, count: q.answered })}</p>
              {/if}
            {/if}
          </li>
        {/each}
      </ol>
    {/if}
  </section>
{:else}
  {#if surveys}<p class="text-stone-700">{t('survey_unpublished')}</p>{/if}
{/each}
