<script lang="ts" generics="L extends Assigned">
  import { onMount, type Snippet } from 'svelte';
  import { Action } from './action.svelte.ts';
  import { api, type Assigned } from './api.ts';
  import Avatar from './Avatar.svelte';
  import CertificateLink from './CertificateLink.svelte';
  import Dialog from './Dialog.svelte';
  import { type Choice, findPeopleAndGroups, ids } from './find.ts';
  import { formatDate, t } from './i18n.svelte.ts';
  import Icon from './Icon.svelte';
  import Picker from './Picker.svelte';
  import ProgressBar from './ProgressBar.svelte';

  /** The page of a course also has the number of its lessons. */
  type Page = { learners: L[]; next: number | null; lesson_count?: number };
  type Props = {
    /** Address of what people have, for example /api/courses/1. */
    path: string;
    texts: { assign: string; empty: string };
    /** How many days people have when no due date is chosen. */
    days: number | null;
    progress: (learner: L, lessons: number) => { value: number; max: number; label: string };
    /** What else can be done with a learner. */
    extra?: Snippet<[L]>;
  };
  let { path, texts, days, progress, extra }: Props = $props();

  let list = $state.raw<Page>();
  let assigning = $state(false);
  let chosen = $state<Choice[]>([]);
  let due = $state('');
  const loading = new Action();
  const assign = new Action();

  const load = (after: number | null) =>
    loading.run(async () => {
      const page = await api<Page>('GET', `${path}/learners?after=${after ?? ''}`);
      list = after && list ? { ...page, learners: [...list.learners, ...page.learners] } : page;
    });
  onMount(() => void load(null));

  const overdue = (l: L) => !!l.due_at && !l.completed_at && !l.handed_in && new Date(l.due_at) < new Date();
  const today = new Date().toLocaleDateString('sv');

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    const ok = await assign.run(() =>
      api('POST', `${path}/learners`, {
        user_ids: ids(chosen, 'person'),
        group_ids: ids(chosen, 'group'),
        // The due date includes the whole day, in the time zone of the person assigning.
        due_at: due ? new Date(`${due}T23:59:59`).toISOString() : null,
      }),
    );
    if (!ok) return;
    assigning = false;
    chosen = [];
    await load(null);
  }

  const remove = (l: L) =>
    loading.run(async () => {
      await api('DELETE', `${path}/learners/${l.id}`);
      list = { ...list!, learners: list!.learners.filter((x) => x.id !== l.id) };
    });
</script>

<button class="button" onclick={() => (assigning = true)}><Icon name="plus" weight={2.2} />{texts.assign}</button>
{#if assigning}
  <Dialog title={texts.assign} onclose={() => (assigning = false)}>
    <form class="mt-5 space-y-4" onsubmit={submit}>
      <Picker label={t('assign_to')} hint={t('assign_hint')} find={findPeopleAndGroups} bind:chosen />
      <div>
        <label class="block">{t('due_date')}
          <input class="field" type="date" min={today} aria-describedby={days ? 'due-hint' : undefined} bind:value={due} />
        </label>
        {#if days}<p id="due-hint" class="mt-1 text-sm text-stone-600">{t('due_default', { days })}</p>{/if}
      </div>
      {#if assign.error}<p class="text-red-700" role="alert">{assign.error}</p>{/if}
      <div class="flex justify-end gap-3">
        <button type="button" class="button-plain" onclick={() => (assigning = false)}>{t('cancel')}</button>
        <button class="button" disabled={assign.busy || !chosen.length}>{texts.assign}</button>
      </div>
    </form>
  </Dialog>
{/if}

{#if loading.error}<p class="mt-4 text-red-700" role="alert">{loading.error}</p>{/if}
{#if list}
  <ul class="card mt-6 divide-y divide-stone-200">
    {#each list.learners as l (l.id)}
      {const { value, max, label } = $derived(progress(l, list.lesson_count ?? 0))}
      <li class="flex flex-wrap items-center gap-x-6 gap-y-2 px-5 py-3.5 md:px-6">
        <div class="flex min-w-0 grow basis-56 items-center gap-3.5">
          <Avatar name={l.name} />
          <div class="min-w-0">
            <span class="block font-semibold">{l.name}</span>
            <span class="block text-sm break-all text-stone-600">{l.email}</span>
          </div>
        </div>
        <div class="w-44">
          <ProgressBar {value} {max} label={l.completed_at ? `${t('my_courses_done')}: ${formatDate(l.completed_at)}` : label} />
        </div>
        <span class="w-40 text-sm {overdue(l) ? 'font-semibold text-red-700' : 'text-stone-600'}">
          {#if l.certificate}<CertificateLink code={l.certificate} of={l.name} />{/if}
          {#if l.completed_at}{:else if l.handed_in}{t('handed_in')}{:else if l.due_at}{t(overdue(l) ? 'overdue' : 'due', { date: formatDate(l.due_at) })}{/if}
        </span>
        <div class="flex flex-wrap gap-x-5 gap-y-1 md:ml-auto">
          {@render extra?.(l)}
          <button class="link" aria-label="{t('remove')}: {l.name}" onclick={() => remove(l)}>{t('remove')}</button>
        </div>
      </li>
    {:else}
      <li class="px-4 py-10 text-center text-stone-600">{texts.empty}</li>
    {/each}
  </ul>
  {#if list.next !== null}
    <button class="button-plain mt-4" disabled={loading.busy} onclick={() => load(list!.next)}>{t('load_more')}</button>
  {/if}
{/if}
