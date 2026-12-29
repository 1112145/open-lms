<script lang="ts">
  import { untrack } from 'svelte';
  import { goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, errorText, type Course } from '#lib/api.ts';
  import { type Choice, findCourses } from '#lib/find.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Picker from '#lib/Picker.svelte';

  let { course, onchange }: { course: Course; onchange: (course: Course) => void } = $props();

  let form = $state(
    untrack(() => ({
      title: course.title,
      description: course.description,
      category: course.category,
      ordered: course.ordered,
      certificate_id: course.certificate_id,
      valid_months: course.valid_months,
      reassign_days: course.reassign_days,
      due_days: course.due_days,
    })),
  );
  let requires = $state(untrack(() => course.requires.map((c): Choice => ({ type: 'course', id: c.id, name: c.title, detail: '' }))));
  let saved = $state(false);
  const action = new Action();
  const categories = api<{ categories: string[] }>('GET', '/api/categories').catch(() => ({ categories: [] }));
  const templates = api<{ templates: { id: number; name: string }[] }>('GET', '/api/certificate-templates').then((r) => r.templates);

  const findOthers = async (query: string) => (await findCourses(query)).filter((c) => c.id !== course.id);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    saved = await action.run(async () => {
      await api('PUT', `/api/courses/${course.id}`, { ...form, require_ids: requires.map((c) => c.id) });
      onchange(await api<Course>('GET', `/api/courses/${course.id}`));
    });
  }

  function remove() {
    if (!confirm(t('confirm_delete', { name: course.title }))) return;
    action.run(async () => {
      await api('DELETE', `/api/courses/${course.id}`);
      await goto('/courses');
    });
  }
</script>

<form class="panel max-w-3xl space-y-5" onsubmit={submit} oninput={() => (saved = false)}>
  <label class="block">{t('course_title')}<input class="field" maxlength="200" required bind:value={form.title} /></label>
  <label class="block">{t('description')}
    <textarea class="field" rows="4" maxlength="5000" bind:value={form.description}></textarea>
  </label>
  <label class="block">{t('category')}
    <input class="field" maxlength="200" list="categories" bind:value={form.category} />
  </label>
  <datalist id="categories">
    {#await categories then { categories }}
      {#each categories as name (name)}<option value={name}></option>{/each}
    {/await}
  </datalist>
  <label class="flex items-center gap-2">
    <input type="checkbox" class="size-4 accent-brand" bind:checked={form.ordered} />{t('ordered')}
  </label>
  <div>
    <Picker label={t('requires')} hint={t('find_course')} find={findOthers} bind:chosen={requires} />
    <p class="mt-1 text-sm text-stone-600">{t('requires_hint')}</p>
  </div>
  <div>
    <label class="block">{t('due_days')}
      <input class="field" type="number" min="1" max="3650" aria-describedby="due-hint" bind:value={form.due_days} />
    </label>
    <p id="due-hint" class="mt-1 text-sm text-stone-600">{t('due_days_hint')}</p>
  </div>
  {#await templates then list}
    <div>
      <label class="block">{t('certificate')}
        <select class="field" disabled={!list.length} aria-describedby="certificate-hint" bind:value={form.certificate_id}>
          <option value={null}>{t('no_certificate')}</option>
          {#each list as template (template.id)}<option value={template.id}>{template.name}</option>{/each}
        </select>
      </label>
      <p id="certificate-hint" class="mt-1 text-sm text-stone-600">{t(list.length ? 'certificate_hint' : 'no_templates_hint')}</p>
    </div>
  {:catch err}
    <p class="text-red-700" role="alert">{errorText(err)}</p>
  {/await}
  {#if form.certificate_id}
    <div>
      <label class="block">{t('valid_months')}
        <input class="field" type="number" min="1" max="1200" aria-describedby="valid-hint" bind:value={form.valid_months} />
      </label>
      <p id="valid-hint" class="mt-1 text-sm text-stone-600">{t('valid_months_hint')}</p>
    </div>
    {#if form.valid_months}
      <div>
        <label class="block">{t('reassign_days')}
          <!-- With more days, learners would get the course back as soon as they complete it. -->
          <input
            class="field"
            type="number"
            min="0"
            max={form.valid_months * 28 - 1}
            aria-describedby="reassign-hint"
            bind:value={form.reassign_days}
          />
        </label>
        <p id="reassign-hint" class="mt-1 text-sm text-stone-600">{t('reassign_days_hint')}</p>
      </div>
    {/if}
  {/if}
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <div class="flex items-center gap-4">
    <button class="button" disabled={action.busy}>{t('save')}</button>
    {#if saved}<span class="text-brand-dark" role="status">{t('saved')}</span>{/if}
    {#if !course.published_at}
      <button type="button" class="ml-auto font-semibold text-red-700 underline-offset-2 hover:underline" onclick={remove}>
        {t('delete_course')}
      </button>
    {/if}
  </div>
</form>
