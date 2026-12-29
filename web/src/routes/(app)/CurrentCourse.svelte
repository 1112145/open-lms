<script lang="ts">
  import type { MyCourse } from '#lib/api.ts';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import Trail from './Trail.svelte';

  /** The course to go on with. */
  let { course, at }: { course: MyCourse; /** The index of the lesson to go on with. */ at: number } = $props();

  let done = $derived(course.lessons.filter((l) => l.done).length);
  let overdue = $derived(!!course.due_at && new Date(course.due_at) < new Date());
  let text = $derived(done || course.last_lesson_id ? t('continue_lesson', { count: at + 1 }) : t('start'));
</script>

<!-- On a phone this fills the screen, right below the bar at the top. -->
<section
  class="-mx-5 -mt-7 grid content-start bg-pine-600 pt-4 pb-9 text-white max-md:min-h-[calc(100dvh-8rem)] md:mx-0 md:mt-6 md:grid-cols-[minmax(0,1fr)_auto] md:overflow-hidden md:rounded-[20px] md:bg-white md:py-0"
  aria-labelledby="current-course"
>
  <div class="bg-pine-600 px-5 md:pt-8 md:pr-0 md:pl-9">
    <h2 id="current-course" class="text-4xl leading-tight font-bold tracking-[-0.025em] wrap-anywhere md:text-[2.5rem]">{course.title}</h2>
    <p class="mt-1.5 text-[0.9375rem] text-pine-50 md:text-base">
      {t('trail_progress', { done, total: course.lessons.length })}
      {#if course.due_at}
        <span class={overdue ? 'font-semibold text-amber-300' : ''}>{t(overdue ? 'overdue' : course.renew_before ? 'renew_by' : 'due', { date: formatDate(course.due_at) })}.</span>
      {/if}
    </p>
  </div>
  <div class="bg-pine-600 px-5 max-md:order-last max-md:pt-3 md:px-9 md:pt-9">
    <a
      class="button button-sun max-md:min-h-[54px] max-md:w-full max-md:rounded-[14px] max-md:text-[1.0625rem] md:min-h-[50px]"
      href="/learn/{course.id}/{course.lessons[at]!.id}"
      aria-label="{text}: {course.title}"
    >
      <svg class="size-[18px]" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4.5v15l12-7.5z" /></svg>{text}
    </a>
  </div>
  <div class="md:col-span-2"><Trail {course} {at} /></div>
</section>
