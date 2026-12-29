<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type AttemptItem, type Learner } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { formatTime, t } from '#lib/i18n.svelte.ts';

  let { courseId, learner, onclose }: { courseId: number; learner: Learner; onclose: () => void } = $props();

  type Item = AttemptItem & { title: string; forgiven: boolean };
  let attempts = $state<Item[]>();
  const action = new Action();
  let path = $derived(`/api/courses/${courseId}/learners/${learner.id}`);

  const load = async () => {
    attempts = (await api<{ attempts: Item[] }>('GET', `${path}/attempts`)).attempts;
  };
  const forgive = () =>
    action.run(async () => {
      await api('POST', `${path}/forgive`);
      await load();
    });
  onMount(() => void action.run(load));
</script>

<Dialog title="{t('quiz_results')}: {learner.name}" {onclose}>
  {#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
  {#if attempts}
    <ul class="mt-4 divide-y divide-stone-200">
      {#each attempts as a (a.id)}
        <li class="py-2">
          <span class="block font-semibold">{a.title}</span>
          <span class="block text-sm text-stone-700">
            {a.submitted_at ? t(a.passed ? 'quiz_passed' : 'quiz_failed', { score: a.score ?? 0 }) : t('quiz_open')}
            · {formatTime(a.submitted_at ?? a.started_at)}{a.forgiven ? ` · ${t('quiz_forgiven')}` : ''}
          </span>
        </li>
      {:else}
        <li class="py-2 text-stone-600">{t('quiz_no_attempts')}</li>
      {/each}
    </ul>
    {#if attempts.some((a) => a.submitted_at && !a.passed && !a.forgiven)}
      <p class="mt-4 text-sm text-stone-600">{t('quiz_forgive_hint')}</p>
      <button class="button mt-2" disabled={action.busy} onclick={forgive}>{t('quiz_forgive')}</button>
    {/if}
  {/if}
  <div class="mt-5 flex justify-end"><button class="button-plain" onclick={onclose}>{t('close')}</button></div>
</Dialog>
