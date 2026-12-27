<script lang="ts">
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Signup } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';

  let { signups, onapproved }: { signups: Signup[]; onapproved: () => Promise<void> } = $props();

  let list = $derived(signups);
  let approved = $state('');
  const action = new Action();

  const decide = (signup: Signup, approve: boolean) =>
    action.run(async () => {
      if (!approve && !confirm(t('confirm_refuse', { name: signup.name }))) return;
      approved = '';
      const path = `/api/signups/${signup.id}`;
      try {
        await (approve ? api('POST', `${path}/approve`) : api('DELETE', path));
        if (approve) {
          approved = signup.name;
          await onapproved();
        }
      } finally {
        // Another administrator may have decided about some of them.
        list = (await api<{ signups: Signup[] }>('GET', '/api/signups')).signups;
      }
    });
</script>

{#if list.length > 0}
  <section class="mt-6" aria-labelledby="waiting">
    <h2 id="waiting" class="text-lg font-semibold">{t('waiting_approval')}</h2>
    <ul class="mt-3 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
      {#each list as signup (signup.id)}
        <li class="flex flex-wrap items-center gap-x-5 gap-y-3 px-4 py-3">
          <div class="mr-auto min-w-0">
            <span class="block font-medium">{signup.name}</span>
            <span class="block text-sm break-all text-stone-600">{signup.email}</span>
          </div>
          <div class="flex items-center gap-5">
            <button class="link" disabled={action.busy} aria-label="{t('refuse')}: {signup.name}" onclick={() => decide(signup, false)}>{t('refuse')}</button>
            <button class="button" disabled={action.busy} aria-label="{t('approve')}: {signup.name}" onclick={() => decide(signup, true)}>{t('approve')}</button>
          </div>
        </li>
      {/each}
    </ul>
  </section>
{/if}
{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
{#if approved}<p class="mt-4 rounded-md bg-brand-soft p-3 text-brand-dark" role="status">{t('approved', { name: approved })}</p>{/if}
