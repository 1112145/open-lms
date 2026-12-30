<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Role } from '#lib/api.ts';
  import { assistantName } from '#lib/assistants.ts';
  import { fill, formatTime, i18n, t } from '#lib/i18n.svelte.ts';
  import { describeRule, type Rule } from '#lib/rule.ts';
  import { texts, type EventKey } from './events.ts';

  type Event = {
    id: number;
    created_at: string;
    actor_name: string;
    action: string;
    target_name: string;
    details: {
      count?: number;
      names?: string[];
      person?: string;
      course?: string;
      path?: string;
      before?: string;
      role?: Role;
      disabled?: boolean;
      manager?: string;
      color?: string;
      domain?: string;
      logo?: boolean;
      rule?: Rule;
      score?: number;
      recipients?: string[];
      assistants?: string[];
      write?: boolean;
      /** The assistant that did it for the person. */
      via?: string;
    };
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

  const say = (key: EventKey, values: Record<string, string | number> = {}) => fill(texts[i18n.locale][key], values);

  function describe(e: Event): string {
    const { count = 0, names = [], person = '', course = '', path = '', before = '', role, disabled, manager, color, domain, logo, rule, score, recipients, assistants, write, via } = e.details;
    // One person is named in the sentence, and several are listed after it.
    const one = count === 1 && names.length === 1;
    const key = `event_${e.action.replaceAll('.', '_')}${one ? '_one' : ''}`;
    if (!(key in texts.en)) return e.action;
    const more = [
      ...(one ? [] : names),
      ...(before && e.action !== 'group.renamed' ? [say('change_name', { before })] : []),
      ...(role ? [e.action === 'user.created' ? t(role) : say('change_role', { role: t(role) })] : []),
      ...(disabled === undefined ? [] : [say(disabled ? 'change_disabled' : 'change_enabled')]),
      ...(manager === undefined ? [] : [say(manager ? 'change_manager' : 'change_no_manager', { manager })]),
      ...(color ? [say('change_color', { color })] : []),
      ...(domain === undefined ? [] : [say(domain ? 'change_domain' : 'change_no_domain', { domain })]),
      ...(rule ? [describeRule(rule)] : []),
      ...(score === undefined ? [] : [`${score}%`]),
      ...(assistants ? (assistants.length ? assistants.map((id) => assistantName(id)) : [say('change_no_assistants')]) : []),
      ...(write === undefined ? [] : [say(write ? 'change_may_write' : 'change_may_read')]),
      ...(recipients?.length ? [say('change_recipients', { names: recipients.join(', ') })] : []),
      ...(logo === undefined ? [] : [say(logo ? 'change_logo' : 'change_no_logo')]),
    ];
    const target = e.action.startsWith('assistant.') ? assistantName(e.target_name, true) : e.target_name;
    const text = say(key as EventKey, { target, count, person: one ? names[0]! : person, course, path, before });
    return (more.length ? `${text}: ${more.join(', ')}` : text) + (via ? ` (${say('via', { assistant: assistantName(via, true) })})` : '');
  }
</script>

{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
{#if list}
  <ul class="card mt-5 divide-y divide-stone-200">
    {#each list.events as e (e.id)}
      <li class="flex flex-wrap gap-x-6 gap-y-1 px-5 py-3.5">
        <span class="min-w-0 grow basis-72"><span class="font-semibold">{e.actor_name || t('automatic')}</span> {describe(e)}</span>
        <time class="text-sm text-stone-600" datetime={e.created_at}>{formatTime(e.created_at)}</time>
      </li>
    {/each}
  </ul>
  {#if list.next !== null}
    <button class="button-plain mt-4" disabled={action.busy} onclick={load}>{t(action.busy ? 'loading' : 'load_more')}</button>
  {/if}
{/if}
