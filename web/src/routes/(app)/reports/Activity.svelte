<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Role } from '#lib/api.ts';
  import { formatTime, t } from '#lib/i18n.svelte.ts';
  import { en, type MessageKey } from '#lib/messages.ts';

  type Event = {
    id: number;
    created_at: string;
    actor_name: string;
    action: string;
    target_name: string;
    details: { count?: number; person?: string; before?: string; role?: Role; disabled?: boolean };
  };
  type Page = { events: Event[]; next: number | null };
  let list = $state<Page>();
  const action = new Action();

  const load = () =>
    action.run(async () => {
      const page = await api<Page>('GET', `/api/events?before=${list?.next ?? ''}`);
      list = { events: [...(list?.events ?? []), ...page.events], next: page.next };
    });
  onMount(() => void load());

  function describe(e: Event): string {
    const key = `event_${e.action.replaceAll('.', '_')}`;
    const { count = 0, person = '', before = '', role, disabled } = e.details;
    if (!(key in en)) return e.action;
    const changes =
      e.action !== 'user.updated'
        ? []
        : [
            ...(before ? [t('change_name', { before })] : []),
            ...(role ? [t('change_role', { role: t(role) })] : []),
            ...(disabled === undefined ? [] : [t(disabled ? 'change_disabled' : 'change_enabled')]),
          ];
    const text = t(key as MessageKey, { target: e.target_name, count, person, before });
    return changes.length ? `${text}: ${changes.join(', ')}` : text;
  }
</script>

{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
{#if list}
  <ul class="mt-5 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
    {#each list.events as e (e.id)}
      <li class="flex flex-wrap gap-x-6 gap-y-1 px-4 py-3">
        <span class="min-w-0 grow basis-72"><span class="font-medium">{e.actor_name}</span> {describe(e)}</span>
        <time class="text-sm text-stone-600" datetime={e.created_at}>{formatTime(e.created_at)}</time>
      </li>
    {/each}
  </ul>
  {#if list.next !== null}
    <button class="button-plain mt-4" disabled={action.busy} onclick={load}>{t(action.busy ? 'loading' : 'load_more')}</button>
  {/if}
{/if}
