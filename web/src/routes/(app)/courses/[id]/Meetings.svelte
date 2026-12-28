<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Meeting } from '#lib/api.ts';
  import { formatTime, t } from '#lib/i18n.svelte.ts';

  let { id }: { id: number } = $props();
  type Person = { id: number; name: string; present: boolean };
  type Roster = { learners: Person[]; next: number | null };
  const url = $derived('/api/courses/' + id + '/meetings');
  const action = new Action();
  let meetings = $state<Meeting[]>([]);
  let providers = $state<string[]>(['link']);
  let title = $state('');
  let start = $state('');
  let minutes = $state(60);
  let provider = $state('link');
  let link = $state('');
  let open = $state<number>();
  let people = $state<Roster>();

  async function load() {
    ({ meetings, providers } = await api<{ meetings: Meeting[]; providers: string[] }>('GET', url));
  }
  onMount(() => void action.run(load));
  function schedule(event: SubmitEvent) {
    event.preventDefault();
    void action.run(async () => {
      await api('POST', url, { title, starts_at: new Date(start).toISOString(), minutes, provider, join_url: link });
      title = start = link = '';
      await load();
    });
  }
  function remove(id: number) {
    if (!confirm(t('remove_meeting'))) return;
    void action.run(async () => { await api('DELETE', url + '/' + id); await load(); });
  }
  function roster(id: number, after?: number) {
    void action.run(async () => {
      const result = await api<Roster>('GET', url + '/' + id + '/attendance?after=' + (after ?? ''));
      people = people && after ? { ...result, learners: [...people.learners, ...result.learners] } : result;
      open = id;
    });
  }
  function mark(person: Person) {
    void action.run(async () => {
      await api('PUT', url + '/' + open + '/attendance', { id: person.id, present: !person.present });
      person.present = !person.present;
    });
  }
</script>

<div class="max-w-2xl space-y-5">
  <form class="grid items-end gap-4 rounded-lg border border-stone-300 bg-white p-5 sm:grid-cols-2" onsubmit={schedule}>
    <label>{t('meeting_title')}<input class="field" required maxlength="200" bind:value={title} /></label>
    <label>{t('meeting_method')}
      <select class="field" bind:value={provider}>
        {#each providers as service (service)}
          <option value={service}>{service === 'link' ? t('meeting_url') : service === 'zoom' ? 'Zoom' : 'Microsoft Teams'}</option>
        {/each}
      </select>
    </label>
    <label>{t('meeting_start')}<input class="field" required type="datetime-local" bind:value={start} /></label>
    <label>{t('meeting_length')}<input class="field" required type="number" min="1" max="1440" bind:value={minutes} /></label>
    {#if provider === 'link'}<label class="sm:col-span-2">{t('meeting_url')}<input class="field" required type="url" placeholder="https://" bind:value={link} /></label>{/if}
    <button class="button justify-self-start" disabled={action.busy}>{t('schedule_meeting')}</button>
  </form>
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  {#each meetings as m (m.id)}
    <section class="space-y-2 border-t border-stone-300 pt-4">
      <h2 class="font-semibold">{m.title}</h2>
      <p class="text-stone-700">{formatTime(m.starts_at)} · {m.minutes} min</p>
      <div class="flex flex-wrap gap-4">
        <a class="link" href={m.join_url} target="_blank" rel="noreferrer">{t('join_meeting')}</a>
        <button class="link" disabled={action.busy} onclick={() => open === m.id ? (open = undefined) : roster(m.id)}>{t('attendance')}</button>
        <button class="link" disabled={action.busy} onclick={() => remove(m.id)}>{t('delete')}</button>
      </div>
      {#if open === m.id && people}
        <fieldset class="space-y-2 rounded-md bg-white p-4">
          <legend class="font-medium">{t('attendance_present')}</legend>
          {#each people.learners as person (person.id)}
            <label class="flex items-center gap-2">
              <input type="checkbox" checked={person.present} disabled={action.busy} onchange={(e) => { e.currentTarget.checked = person.present; mark(person); }} />
              {person.name}
            </label>
          {:else}<p>{t('no_learners')}</p>{/each}
          {#if people.next}<button class="link" disabled={action.busy} onclick={() => roster(m.id, people!.next!)}>{t('load_more')}</button>{/if}
        </fieldset>
      {/if}
    </section>
  {/each}
</div>
