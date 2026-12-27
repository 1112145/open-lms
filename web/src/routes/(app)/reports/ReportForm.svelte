<script lang="ts">
  import { untrack } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { type Choice, findCourses, findGroups, findPaths, findPeople, ids } from '#lib/find.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Picker from '#lib/Picker.svelte';
  import { certificates, progress, type SavedReport, schedules, subject, weekday } from './saved.ts';

  let { report, onsaved, onclose }: { report?: SavedReport; onsaved: () => Promise<void>; onclose: () => void } = $props();

  const old = untrack(() => report);
  const chosen = (type: Choice['type'], ref?: { id: number; name: string }): Choice[] => (ref?.id ? [{ type, id: ref.id, name: ref.name, detail: '' }] : []);

  let form = $state({
    name: old?.name ?? '',
    subject: old ? subject(old) : ('progress_all' as const),
    days: old?.days,
    courses: old?.courses.type ?? 'all',
    people: old?.people.type ?? 'all',
    format: old?.format ?? 'xlsx',
    every: old?.every ?? 'never',
    weekday: old?.every === 'week' ? old.on_day : 1,
    monthDay: old?.every === 'month' ? old.on_day : 1,
  });
  let courses = $state(chosen(old?.courses.type === 'path' ? 'path' : 'course', old?.courses));
  let people = $state(chosen(old?.people.type === 'group' ? 'group' : 'person', old?.people));
  let recipients = $state((old?.recipients ?? []).map((p): Choice => ({ type: 'person', id: p.id, name: p.name, detail: p.email })));
  const action = new Action();

  let incomplete = $derived(
    (form.courses !== 'all' && !courses.length) || (form.people !== 'all' && !people.length) || (form.every !== 'never' && !recipients.length),
  );

  function submit(event: SubmitEvent) {
    event.preventDefault();
    const [content, status] = form.subject.split('_');
    void action.run(async () => {
      await api(old ? 'PUT' : 'POST', `/api/reports/saved${old ? `/${old.id}` : ''}`, {
        name: form.name,
        content,
        status: status === 'all' ? '' : status,
        days: form.days ?? null,
        courses: { type: form.courses, id: courses[0]?.id ?? 0 },
        people: { type: form.people, id: people[0]?.id ?? 0 },
        format: form.format,
        every: form.every,
        on_day: { never: 0, day: 0, week: form.weekday, month: form.monthDay }[form.every],
        recipient_ids: ids(recipients, 'person'),
      });
      await onsaved();
    });
  }
</script>

{#snippet days(kind: 'completed' | 'expiring')}
  <div>
    <label class="block font-semibold">{t(`report_days_${kind}`)}
      <input class="field font-normal" type="number" min="1" max="3650" required={kind === 'expiring'} aria-describedby="days-hint" bind:value={form.days} />
    </label>
    <p id="days-hint" class="mt-1 text-sm text-stone-600">{t(`report_days_${kind}_hint`)}</p>
  </div>
{/snippet}

<Dialog wide title={t(old ? 'edit_report' : 'new_report')} {onclose}>
  <form class="mt-5 space-y-5" onsubmit={submit}>
    <label class="block font-semibold">{t('report_name')}
      <input class="field font-normal" required maxlength="200" autocomplete="off" bind:value={form.name} />
    </label>
    <div class="grid gap-x-6 gap-y-5 sm:grid-cols-2">
      <label class="block font-semibold">{t('report_content')}
        <select class="field font-normal" bind:value={form.subject} onchange={() => (form.days = form.subject === 'certificates_expiring' ? 30 : undefined)}>
          <optgroup label={t('report_progress')}>
            {#each progress as s (s)}<option value={s}>{t(`report_${s}`)}</option>{/each}
          </optgroup>
          <optgroup label={t('certificates')}>
            {#each certificates as s (s)}<option value={s}>{t(`report_${s}`)}</option>{/each}
          </optgroup>
        </select>
      </label>
      {#if form.subject === 'progress_completed'}{@render days('completed')}{:else if form.subject === 'certificates_expiring'}{@render days('expiring')}{/if}
    </div>
    <div class="grid gap-x-6 gap-y-5 sm:grid-cols-2">
      <div class="space-y-3">
        <label class="block font-semibold">{t('courses')}
          <select class="field font-normal" bind:value={form.courses} onchange={() => (courses = [])}>
            {#each ['all', 'course', 'path'] as const as type (type)}<option value={type}>{t(`report_courses_${type}`)}</option>{/each}
          </select>
        </label>
        {#if form.courses === 'course'}
          <Picker label={t('choose_course')} hint={t('find_course')} find={findCourses} limit={1} bind:chosen={courses} />
        {:else if form.courses === 'path'}
          <Picker label={t('choose_path')} hint={t('find_path')} find={findPaths} limit={1} bind:chosen={courses} />
        {/if}
      </div>
      <div class="space-y-3">
        <label class="block font-semibold">{t('report_people')}
          <select class="field font-normal" bind:value={form.people} onchange={() => (people = [])}>
            {#each ['all', 'group', 'team'] as const as type (type)}<option value={type}>{t(`report_people_${type}`)}</option>{/each}
          </select>
        </label>
        {#if form.people === 'group'}
          <Picker label={t('choose_group')} hint={t('find_group')} find={findGroups} limit={1} bind:chosen={people} />
        {:else if form.people === 'team'}
          <Picker label={t('manager')} hint={t('assign_hint')} find={findPeople} limit={1} bind:chosen={people} />
        {/if}
      </div>
      <div>
        <label class="block font-semibold">{t('report_schedule')}
          <select class="field font-normal" aria-describedby="schedule-hint" bind:value={form.every}>
            {#each schedules as every (every)}<option value={every}>{t(`report_every_${every}`)}</option>{/each}
          </select>
        </label>
        {#if form.every !== 'never'}<p id="schedule-hint" class="mt-1 text-sm text-stone-600">{t('report_schedule_hint')}</p>{/if}
      </div>
      {#if form.every === 'week'}
        <label class="block font-semibold">{t('report_weekday')}
          <select class="field font-normal" bind:value={form.weekday}>
            {#each { length: 7 }, i}<option value={i + 1}>{weekday(i + 1)}</option>{/each}
          </select>
        </label>
      {:else if form.every === 'month'}
        <div>
          <label class="block font-semibold">{t('report_month_day')}
            <select class="field font-normal" aria-describedby="month-hint" bind:value={form.monthDay}>
              {#each { length: 31 }, i}<option value={i + 1}>{i + 1}</option>{/each}
            </select>
          </label>
          {#if form.monthDay > 28}<p id="month-hint" class="mt-1 text-sm text-stone-600">{t('report_month_day_hint')}</p>{/if}
        </div>
      {/if}
    </div>
    <div>
      <div class="font-semibold [&_input]:font-normal [&_ul]:font-normal">
        <Picker label={t('report_recipients')} hint={t('assign_hint')} find={findPeople} limit={50} bind:chosen={recipients} />
      </div>
      <p class="mt-1 text-sm text-stone-600">{t('report_recipients_hint')}</p>
    </div>
    <fieldset class="flex flex-wrap gap-x-6 gap-y-2">
      <legend class="mb-1 font-semibold">{t('report_format')}</legend>
      <label class="flex items-baseline gap-2"><input type="radio" value="xlsx" bind:group={form.format} />Excel</label>
      <label class="flex items-baseline gap-2"><input type="radio" value="csv" bind:group={form.format} />CSV</label>
    </fieldset>
    {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
    <div class="flex justify-end gap-3 pt-2">
      <button type="button" class="button-plain" onclick={onclose}>{t('cancel')}</button>
      <button class="button" disabled={action.busy || incomplete}>{t(old ? 'save' : 'create')}</button>
    </div>
  </form>
</Dialog>
