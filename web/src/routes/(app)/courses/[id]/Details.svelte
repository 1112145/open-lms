<script lang="ts">
  import { untrack } from 'svelte';
  import { goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Course } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';

  let { course, onchange }: { course: Course; onchange: (course: Course) => void } = $props();

  let form = $state(
    untrack(() => ({
      title: course.title,
      description: course.description,
      category: course.category,
      ordered: course.ordered,
    })),
  );
  let saved = $state(false);
  const action = new Action();
  const categories = api<{ categories: string[] }>('GET', '/api/categories').catch(() => ({ categories: [] }));

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    saved = await action.run(async () => {
      await api('PUT', `/api/courses/${course.id}`, form);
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

<form class="max-w-xl space-y-4" onsubmit={submit} oninput={() => (saved = false)}>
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
    <input type="checkbox" class="size-4 accent-teal-700" bind:checked={form.ordered} />{t('ordered')}
  </label>
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <div class="flex items-center gap-4">
    <button class="button" disabled={action.busy}>{t('save')}</button>
    {#if saved}<span class="text-teal-800" role="status">{t('saved')}</span>{/if}
    {#if !course.published_at}
      <button type="button" class="ml-auto text-red-700 underline underline-offset-2" onclick={remove}>
        {t('delete_course')}
      </button>
    {/if}
  </div>
</form>
