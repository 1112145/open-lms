<script lang="ts">
  import type { MyCourse } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import { lessonType } from '#lib/lesson.ts';

  /** The lessons around the one to go on with, along a way up a hill. On a phone the way goes down. */
  let { course, at }: { course: MyCourse; /** The index of the lesson to go on with. */ at: number } = $props();

  // More lessons would not leave enough room for their titles.
  const most = 5;
  let first = $derived(Math.max(0, Math.min(at - 2, course.lessons.length - most)));
  let lessons = $derived(course.lessons.slice(first, first + most));
  let current = $derived(at - first);

  type Point = [x: number, y: number];
  const heights = [[92], [132, 60], [146, 84, 44], [146, 92, 70, 38], [150, 110, 92, 62, 38]];
  const valleys = [12, 36, 28, 32];

  /** On a grid of 1000 by 210. */
  let hill = $derived(lessons.map((_, i): Point => [((i + 0.5) / lessons.length) * 1000, heights[lessons.length - 1]![i]!]));
  /** In pixels. */
  let way = $derived(lessons.map((_, i): Point => [[58, 110, 70, 106, 64][i]!, 62 + 117 * i]));

  /** Passes a valley between any two points. */
  const across = (points: Point[]): Point[] =>
    points.flatMap(([x, y], i) => (i ? [[(points[i - 1]![0] + x) / 2, points[i - 1]![1] + valleys[i - 1]!] satisfies Point, [x, y] satisfies Point] : [[x, y] satisfies Point]));

  /** Draws a line that is level at every point, or upright at every point. */
  function curve([start, ...rest]: Point[], upright = false): string {
    let [x, y] = start!;
    let d = `M${x} ${y}`;
    for (const [toX, toY] of rest) {
      const [midX, midY] = [(x + toX) / 2, (y + toY) / 2];
      d += upright ? `C${x} ${midY} ${toX} ${midY} ${toX} ${toY}` : `C${midX} ${y} ${midX} ${toY} ${toX} ${toY}`;
      [x, y] = [toX, toY];
    }
    return d;
  }

  let done = $derived(curve([[0, 180], ...across(hill.slice(0, current + 1))]));
  let ahead = $derived(curve([...across(hill).slice(2 * current), [1000, 48]]));
  let all = $derived(curve([[0, 180], ...across(hill), [1000, 48]]));
</script>

<div class="relative h-(--height) md:h-auto" style:--height="{117 * lessons.length + 10}px">
  <svg class="hidden h-[210px] w-full bg-pine-600 md:block" viewBox="0 0 1000 210" preserveAspectRatio="none" fill="none" aria-hidden="true">
    <path d="{all}V210H0Z" class="fill-pine-700" />
    <path d="{done}V210H0Z" class="fill-pine-900" />
    <path d={ahead} class="stroke-pine-300" stroke-width="3" stroke-dasharray="3 8" stroke-linecap="round" vector-effect="non-scaling-stroke" />
    <path d={done} class="stroke-amber-400" stroke-width="4" stroke-linecap="round" vector-effect="non-scaling-stroke" />
  </svg>
  <svg class="absolute inset-0 size-full md:hidden" fill="none" aria-hidden="true">
    <path d={curve(way.slice(current), true)} class="stroke-pine-300" stroke-width="4" stroke-dasharray="2 10" stroke-linecap="round" />
    <path d={curve([[40, 0], ...way.slice(0, current + 1)], true)} class="stroke-amber-400" stroke-width="5" stroke-linecap="round" />
  </svg>

  <ol class="md:grid md:grid-cols-(--columns) md:bg-white md:text-stone-900" style:--columns="repeat({lessons.length}, minmax(0, 1fr))">
    {#each lessons as lesson, i (lesson.id)}
      {const now = $derived(i === current)}
      <li
        style:--x="{hill[i]![0] / 10}%"
        style:--y="{hill[i]![1]}px"
        style:--way-x="{way[i]![0]}px"
        style:--way-y="{way[i]![1]}px"
        class="max-md:absolute max-md:top-(--way-y) max-md:right-5 max-md:left-[calc(var(--way-x)+2.375rem)] max-md:-translate-y-1/2 md:border-t-4 {i <= current
          ? 'md:border-amber-400'
          : 'md:border-stone-300'} {now ? 'md:bg-amber-50' : ''}"
      >
        <!-- On a phone the point is next to the text, which is what it is placed from. -->
        <span
          aria-hidden="true"
          class="absolute flex -translate-1/2 items-center justify-center rounded-full max-md:top-1/2 max-md:-left-[2.375rem] md:top-(--y) md:left-(--x) {now
            ? 'size-[50px] border-6 border-amber-400 bg-white md:size-[42px] md:border-5'
            : lesson.done
              ? 'size-9 bg-amber-400 text-pine-900 md:size-[30px]'
              : 'size-9 border-2 border-pine-300 bg-pine-600 md:size-[30px]'}"
          >{#if lesson.done && !now}<Icon name="check" weight={2.6} />{/if}</span
        >
        <div class="px-4 md:p-5 {now ? 'max-md:flex max-md:min-h-18 max-md:flex-col max-md:justify-center max-md:rounded-[14px] max-md:bg-white max-md:py-2.5 max-md:text-stone-900' : ''}">
          <p class="line-clamp-2 font-semibold md:line-clamp-3 wrap-anywhere">
            {#if lesson.locked}
              {first + i + 1}. {lesson.title}
            {:else}
              <a class="underline-offset-2 hover:underline" href="/learn/{course.id}/{lesson.id}">{first + i + 1}. {lesson.title}</a>
            {/if}
          </p>
          <p class="mt-0.5 text-sm first-letter:uppercase {now ? 'text-amber-800' : 'text-pine-50 md:text-stone-600'}">
            <span class="max-md:hidden">{lessonType(lesson.kind, lesson.content_type)},</span>
            {#if lesson.done}{t('trail_done')}{:else if now}{t(lesson.id === course.last_lesson_id ? 'trail_now' : 'trail_next')}{:else if lesson.locked}{t('trail_locked', { count: first + i })}{:else}{t('trail_open')}{/if}
          </p>
        </div>
      </li>
    {/each}
  </ol>
</div>
