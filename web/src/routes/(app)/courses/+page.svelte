<script lang="ts">
  import { goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type CoursePage } from '#lib/api.ts';
  import Authoring from '#lib/Authoring.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import CreateDialog from '#lib/CreateDialog.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import Ridge from '#lib/Ridge.svelte';
  import SearchBox from '#lib/SearchBox.svelte';
  import type { PageProps } from './$types';
  import Head from './Head.svelte';

  let { data }: PageProps = $props();

  let list = $derived(data.first);
  let query = $state('');
  let creating = $state(false);
  const more = new Action();

  const load = (q: string, before = '') =>
    api<CoursePage>('GET', `/api/courses?q=${encodeURIComponent(q)}&before=${before}`);

  async function create(title: string) {
    const { id } = await api<{ id: number }>('POST', '/api/courses', { title });
    await goto(`/courses/${id}`);
  }
</script>

<svelte:head><title>{t('courses')} · {brand.name}</title></svelte:head>

<Head create={t('new_course')} oncreate={() => (creating = true)}>
  <SearchBox label={t('find_courses')} bind:query search={load} onresult={(page) => (list = page)} />
</Head>
{#if creating}
  <CreateDialog title={t('new_course')} label={t('course_title')} {create} onclose={() => (creating = false)} />
{/if}

{#if brand.ai}<Authoring />{/if}

{#if list.courses.length}
  <ul class="mt-6 grid grid-cols-[repeat(auto-fill,minmax(min(18rem,100%),1fr))] gap-6">
    {#each list.courses as course (course.id)}
      <li class="card relative flex flex-col overflow-hidden hover:shadow-md">
        <Ridge id={course.id} />
        <div class="flex grow flex-col px-5 pt-4.5 pb-5">
          <h2 class="text-lg leading-snug font-bold wrap-anywhere">
            <!-- The whole card leads to the course. -->
            <a class="after:absolute after:inset-0 after:rounded-2xl" href="/courses/{course.id}">{course.title}</a>
          </h2>
          <p class="mt-1 text-sm text-stone-600 first-letter:uppercase">{[course.category, t('course_by', { name: course.owner_name })].filter(Boolean).join(', ')}</p>
          <div class="mt-auto flex flex-wrap items-center justify-between gap-x-4 gap-y-2 pt-4 text-sm">
            <span class="text-stone-700">{t('lessons_count', { count: course.lessons })}</span>
            {#if course.waiting}
              <a class="link relative z-1 mr-auto" href="/courses/{course.id}?tab=submissions" aria-label="{course.title}, {t('work_waiting', { count: course.waiting })}">
                {t('work_waiting', { count: course.waiting })}
              </a>
            {/if}
            <span class="pill {course.published ? 'bg-pine-50 text-pine-700' : 'bg-stone-200 text-stone-700'}">
              {t(course.published ? 'published' : 'draft')}
            </span>
          </div>
        </div>
      </li>
    {/each}
  </ul>
{:else}
  <p class="card mt-6 px-5 py-14 text-center text-stone-600">{t(query ? 'no_results' : 'no_managed_courses')}</p>
{/if}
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
