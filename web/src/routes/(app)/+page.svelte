<script lang="ts">
  import type { MyCourseItem } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import CertificateLink from '#lib/CertificateLink.svelte';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import ProgressBar from '#lib/ProgressBar.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  const overdue = (c: MyCourseItem) => !!c.due_at && !c.completed_at && new Date(c.due_at) < new Date();
</script>

<svelte:head><title>{t('my_courses')} · {brand.name}</title></svelte:head>

<h1 class="text-2xl font-semibold">{t('my_courses')}</h1>
{#if data.courses.length === 0}
  <div class="mt-6 rounded-lg border border-dashed border-stone-400 px-6 py-14 text-center">
    <p class="font-medium">{t('no_courses')}</p>
    <p class="mt-1 text-stone-600">{t('no_courses_hint')}</p>
  </div>
{/if}
<ul class="mt-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
  {#each data.courses as course (course.id)}
    <li class="flex flex-col rounded-lg border border-stone-300 bg-white p-5">
      {#if course.category}<p class="text-sm text-stone-600">{course.category}</p>{/if}
      <h2 class="text-lg font-semibold">{course.title}</h2>
      <p class="mt-1 line-clamp-3 text-stone-700">{course.description}</p>
      <div class="mt-auto pt-4">
        <ProgressBar
          value={course.lessons_done}
          max={course.lesson_count}
          label={t('progress_of', { done: course.lessons_done, total: course.lesson_count })}
        />
        <div class="mt-3 flex items-center justify-between gap-3">
          <a
            class={course.completed_at ? 'button-plain' : 'button'}
            href="/learn/{course.id}"
            aria-label="{t(course.completed_at ? 'review' : course.lessons_done ? 'continue_course' : 'start')}: {course.title}"
            >{t(course.completed_at ? 'review' : course.lessons_done ? 'continue_course' : 'start')}</a
          >
          {#if course.certificate}
            <CertificateLink code={course.certificate} of={course.title} />
          {:else if course.completed_at}
            <span class="text-sm font-medium text-brand-dark">{t('my_courses_done')}</span>
          {:else if course.due_at}
            <span class="text-right text-sm {overdue(course) ? 'font-medium text-red-700' : 'text-stone-600'}">
              {t(overdue(course) ? 'overdue' : course.renew_before ? 'renew_by' : 'due', { date: formatDate(course.due_at) })}
            </span>
          {/if}
        </div>
      </div>
    </li>
  {/each}
</ul>
