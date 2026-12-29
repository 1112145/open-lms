<script lang="ts">
  import { invalidateAll } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import { describeRule } from '#lib/rule.ts';
  import type { PageProps } from './$types';
  import RuleForm from './RuleForm.svelte';

  let { data }: PageProps = $props();

  let creating = $state(false);
  const action = new Action();

  async function created() {
    await invalidateAll();
    creating = false;
  }

  const remove = (id: number) =>
    action.run(async () => {
      await api('DELETE', `/api/rules/${id}`);
      await invalidateAll();
    });
</script>

<svelte:head><title>{t('automation')} · {brand.name}</title></svelte:head>

<div class="mt-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
  <p class="max-w-prose text-stone-600">{t('rules_hint')}</p>
  <button class="button" onclick={() => (creating = true)}><Icon name="plus" weight={2.2} />{t('new_rule')}</button>
</div>
{#if creating}<RuleForm oncreated={created} onclose={() => (creating = false)} />{/if}

{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
<ul class="card mt-6 divide-y divide-stone-200">
  {#each data.rules as rule (rule.id)}
    {const text = $derived(describeRule(rule))}
    <li class="flex items-center justify-between gap-6 px-5 py-3.5">
      {text}
      <button class="link" disabled={action.busy} aria-label="{t('remove')}: {text}" onclick={() => remove(rule.id)}>{t('remove')}</button>
    </li>
  {:else}
    <li class="px-4 py-10 text-center">
      <p class="font-semibold">{t('no_rules')}</p>
      <p class="mt-1 text-stone-600">{t('no_rules_hint')}</p>
    </li>
  {/each}
</ul>
