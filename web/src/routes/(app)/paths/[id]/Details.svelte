<script lang="ts">
  import { untrack } from 'svelte';
  import { goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Path } from '#lib/api.ts';
  import { findCourses } from '#lib/find.ts';
  import Finder from '#lib/Finder.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';

  let { path, onchange }: { path: Path; onchange: (path: Path) => void } = $props();

  let form = $state(untrack(() => ({ ...path })));
  let saved = $state(false);
  const action = new Action();

  function setCourses(courses: Path['courses']) {
    form.courses = courses;
    saved = false;
  }

  function move(from: number, to: number) {
    const courses = [...form.courses];
    courses.splice(to, 0, ...courses.splice(from, 1));
    setCourses(courses);
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    const { name, description, ordered, due_days, courses } = form;
    saved = await action.run(async () => {
      await api('PUT', `/api/paths/${path.id}`, { name, description, ordered, due_days, course_ids: courses.map((c) => c.id) });
      onchange(await api<Path>('GET', `/api/paths/${path.id}`));
    });
  }

  function remove() {
    if (!confirm(t('confirm_delete_path', { name: path.name }))) return;
    action.run(async () => {
      await api('DELETE', `/api/paths/${path.id}`);
      await goto('/paths');
    });
  }
</script>

<form class="panel max-w-3xl space-y-5" onsubmit={submit} oninput={() => (saved = false)}>
  <label class="block">{t('path_name')}<input class="field" maxlength="200" required bind:value={form.name} /></label>
  <label class="block">{t('description')}
    <textarea class="field" rows="3" maxlength="5000" bind:value={form.description}></textarea>
  </label>
  <fieldset>
    <legend class="font-semibold">{t('courses')}</legend>
    <ol class="box mt-2 mb-4 divide-y divide-stone-200">
      {#each form.courses as course, i (course.id)}
        <li class="flex items-center gap-2 py-1 pr-2 pl-4">
          <span class="w-6 text-stone-600 tabular-nums">{i + 1}</span>
          <a class="mr-auto min-w-0 py-1 font-semibold underline-offset-2 hover:underline" href="/courses/{course.id}">{course.title}</a>
          <button type="button" class="button-icon" aria-label="{t('move_up')}: {course.title}" disabled={i === 0} onclick={() => move(i, i - 1)}><Icon name="up" /></button>
          <button type="button" class="button-icon" aria-label="{t('move_down')}: {course.title}" disabled={i === form.courses.length - 1} onclick={() => move(i, i + 1)}><Icon name="down" /></button>
          <button type="button" class="button-icon" aria-label="{t('remove')}: {course.title}" onclick={() => setCourses(form.courses.filter((c) => c !== course))}><Icon name="close" /></button>
        </li>
      {:else}
        <li class="px-4 py-6 text-center text-stone-600">{t('path_no_courses')}</li>
      {/each}
    </ol>
    <Finder
      label={t('add_course')}
      hint={t('find_course')}
      find={findCourses}
      taken={form.courses.map((c) => ({ type: 'course', id: c.id, name: c.title, detail: '' }))}
      onchoose={(c) => setCourses([...form.courses, { id: c.id, title: c.name }])}
    />
  </fieldset>
  <label class="flex items-center gap-2">
    <input type="checkbox" class="size-4 accent-brand" bind:checked={form.ordered} />{t('path_ordered')}
  </label>
  <div>
    <label class="block">{t('due_days')}
      <input class="field" type="number" min="1" max="3650" aria-describedby="due-hint" bind:value={form.due_days} />
    </label>
    <p id="due-hint" class="mt-1 text-sm text-stone-600">{t('due_days_hint')}</p>
  </div>
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <div class="flex items-center gap-4">
    <button class="button" disabled={action.busy} aria-describedby="change-hint">{t('save')}</button>
    {#if saved}<span class="text-brand-dark" role="status">{t('saved')}</span>{/if}
    <button type="button" class="ml-auto font-semibold text-red-700 underline-offset-2 hover:underline" onclick={remove}>{t('delete_path')}</button>
  </div>
  <p id="change-hint" class="text-sm text-stone-600">{t('path_change_hint')}</p>
</form>
