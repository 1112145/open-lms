<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { type Choice, findCourses, findGroups, findPaths } from '#lib/find.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Picker from '#lib/Picker.svelte';
  import { gifts, triggers } from '#lib/rule.ts';

  let { oncreated, onclose }: { oncreated: () => Promise<void>; onclose: () => void } = $props();

  let on = $state<(typeof triggers)[number]>('group');
  let onChosen = $state<Choice[]>([]);
  let give = $state<(typeof gifts)[number]>('course');
  let giveChosen = $state<Choice[]>([]);
  const action = new Action();
  const find = { group: findGroups, course: findCourses, path: findPaths };

  function submit(event: SubmitEvent) {
    event.preventDefault();
    void action.run(async () => {
      await api('POST', '/api/rules', { on: { type: on, id: onChosen[0]?.id ?? 0 }, give: { type: give, id: giveChosen[0]!.id } });
      await oncreated();
    });
  }
</script>

{#snippet pick(type: keyof typeof find, chosen: Choice[], set: (chosen: Choice[]) => void)}
  {#key type}
    <Picker label={t(`choose_${type}`)} hint={t(`find_${type}`)} find={find[type]} limit={1} bind:chosen={() => chosen, set} />
  {/key}
{/snippet}

<Dialog title={t('new_rule')} {onclose}>
  <form class="mt-5 space-y-4" onsubmit={submit}>
    <label class="block font-semibold">{t('rule_when')}
      <select class="field font-normal" bind:value={on} onchange={() => (onChosen = [])}>
        {#each triggers as type (type)}<option value={type}>{t(`rule_on_${type}`)}</option>{/each}
      </select>
    </label>
    {#if on !== 'account'}{@render pick(on, onChosen, (c) => (onChosen = c))}{/if}
    <label class="block pt-2 font-semibold">{t('rule_then')}
      <select class="field font-normal" bind:value={give} onchange={() => (giveChosen = [])}>
        {#each gifts as type (type)}<option value={type}>{t(`rule_give_${type}`)}</option>{/each}
      </select>
    </label>
    {@render pick(give, giveChosen, (c) => (giveChosen = c))}
    {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
    <div class="flex justify-end gap-3 pt-2">
      <button type="button" class="button-plain" onclick={onclose}>{t('cancel')}</button>
      <button class="button" disabled={action.busy || !giveChosen.length || (on !== 'account' && !onChosen.length)}>{t('create')}</button>
    </div>
  </form>
</Dialog>
