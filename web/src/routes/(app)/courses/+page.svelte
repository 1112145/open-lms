<script lang="ts">
  import { goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type CoursePage } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import SearchBox from '#lib/SearchBox.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let list = $derived(data.first);
  let query = $state('');
  let creating = $state(false);
  let title = $state('');
  const create = new Action();
  const more = new Action();

  const load = (q: string, before = '') =>
    api<CoursePage>('GET', `/api/courses?q=${encodeURIComponent(q)}&before=${before}`);

  function submit(event: SubmitEvent) {
    event.preventDefault();
    create.run(async () => {
      const { id } = await api<{ id: number }>('POST', '/api/courses', { title });
      await goto(`/courses/${id}`);
    });
  }
</script>

<svelte:head><title>{t('courses')} · {brand.name}</title></svelte:head>

<div class="flex items-center justify-between gap-4">
  <h1 class="text-2xl font-semibold">{t('courses')}</h1>
  <button class="button" onclick={() => (creating = true)}>{t('new_course')}</button>
</div>

{#if creating}
  <Dialog title={t('new_course')} onclose={() => (creating = false)}>
    <form class="mt-5 space-y-4" onsubmit={submit}>
      <label class="block">{t('course_title')}<input class="field" maxlength="200" required bind:value={title} /></label>
      {#if create.error}<p class="text-red-700" role="alert">{create.error}</p>{/if}
      <div class="flex justify-end gap-3">
        <button type="button" class="button-plain" onclick={() => (creating = false)}>{t('cancel')}</button>
        <button class="button" disabled={create.busy}>{t('create')}</button>
      </div>
    </form>
  </Dialog>
{/if}

<SearchBox bind:query search={load} onresult={(page) => (list = page)} />

<ul class="mt-4 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
  {#each list.courses as course (course.id)}
    <li class="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3">
      <div class="min-w-0 grow">
        <a class="font-medium text-brand-dark underline underline-offset-2" href="/courses/{course.id}">{course.title}</a>
        <p class="text-sm text-stone-600">{[course.category, course.owner_name].filter(Boolean).join(' · ')}</p>
      </div>
      <span class="text-sm {course.published ? 'text-brand-dark' : 'text-stone-600'}">
        {t(course.published ? 'published' : 'draft')}
      </span>
    </li>
  {:else}
    <li class="px-4 py-10 text-center text-stone-600">{t(query ? 'no_results' : 'no_managed_courses')}</li>
  {/each}
</ul>
{#if more.error}<p class="mt-4 text-red-700" role="alert">{more.error}</p>{/if}
{#if list.next !== null}
  <button
    class="button-plain mt-4"
    disabled={more.busy}
    onclick={() =>
      more.run(async () => {
        const page = await load(query, String(list.next));
        list = { courses: [...list.courses, ...page.courses], next: page.next };
      })}>{t('load_more')}</button
  >
{/if}
