<script lang="ts">
  import { goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, type Chapter, type Course, type LessonKind } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import type { MessageKey } from '#lib/messages.ts';

  let { course, onchange }: { course: Course; onchange: (course: Course) => void } = $props();

  type Draft = Omit<Chapter, 'id'> & { id: number | null };
  const action = new Action();
  /** The chapter a new lesson goes into, while the form is open. */
  let addingTo = $state<number>();
  let title = $state('');
  let kind = $state<LessonKind>('page');
  const kinds: [LessonKind, MessageKey][] = [
    ['page', 'kind_page'],
    ['file', 'kind_file'],
    ['scorm', 'kind_scorm'],
    ['lti', 'kind_lti'],
    ['cmi5', 'kind_cmi5'],
    ['embed', 'kind_embed'],
    ['quiz', 'kind_quiz'],
    ['assignment', 'kind_assignment'],
    ['survey', 'kind_survey'],
  ];

  const save = (chapters: Draft[]) =>
    action.run(async () => {
      onchange(
        await api<Course>('PUT', `/api/courses/${course.id}/outline`, {
          chapters: chapters.map((c) => ({ id: c.id, title: c.title, lessons: c.lessons.map((l) => l.id) })),
        }),
      );
    });

  const copy = (): Draft[] => course.chapters.map((c) => ({ ...c, lessons: [...c.lessons] }));

  function rename(index: number, input: HTMLInputElement) {
    const chapters = copy();
    const name = input.value.trim();
    if (!name) {
      input.value = chapters[index]!.title;
      return;
    }
    chapters[index]!.title = name;
    save(chapters);
  }

  function moveChapter(index: number, by: number) {
    const chapters = copy();
    chapters.splice(index + by, 0, ...chapters.splice(index, 1));
    save(chapters);
  }

  /** Moves a lesson one place, and into the neighbouring chapter at either end. */
  function moveLesson(chapter: number, index: number, by: number) {
    const chapters = copy();
    const [lesson] = chapters[chapter]!.lessons.splice(index, 1);
    const target = index + by;
    if (target >= 0 && target <= chapters[chapter]!.lessons.length) {
      chapters[chapter]!.lessons.splice(target, 0, lesson!);
    } else if (by < 0) {
      chapters[chapter - 1]!.lessons.push(lesson!);
    } else {
      chapters[chapter + 1]!.lessons.unshift(lesson!);
    }
    save(chapters);
  }

  function removeLesson(id: number, name: string) {
    if (!confirm(t('confirm_delete', { name }))) return;
    action.run(async () => {
      await api('DELETE', `/api/courses/${course.id}/lessons/${id}`);
      onchange(await api<Course>('GET', `/api/courses/${course.id}`));
    });
  }

  function addLesson(event: SubmitEvent) {
    event.preventDefault();
    action.run(async () => {
      const { id } = await api<{ id: number }>('POST', `/api/courses/${course.id}/lessons`, {
        chapter_id: addingTo,
        title,
        kind,
      });
      await goto(`/courses/${course.id}/lessons/${id}`);
    });
  }
</script>

{#snippet arrows(name: string, up: false | (() => void), down: false | (() => void))}
  <span class="flex">
    <button class="px-2 py-1 disabled:opacity-30" aria-label="{t('move_up')}: {name}" disabled={!up || action.busy} onclick={up || undefined}>↑</button>
    <button class="px-2 py-1 disabled:opacity-30" aria-label="{t('move_down')}: {name}" disabled={!down || action.busy} onclick={down || undefined}>↓</button>
  </span>
{/snippet}

{#if addingTo !== undefined}
  <Dialog title={t('add_lesson')} onclose={() => (addingTo = undefined)}>
    <form class="mt-5 space-y-4" onsubmit={addLesson}>
      <label class="block">{t('lesson_title')}<input class="field" maxlength="200" required bind:value={title} /></label>
      <fieldset class="space-y-2">
        <legend>{t('lesson_kind')}</legend>
        {#each kinds.filter(([v]) => v === 'lti' ? brand.lti : v === 'cmi5' ? brand.cmi5 : v === 'scorm' ? brand.scorm : true) as [value, label] (value)}
          <label class="flex items-center gap-2">
            <input type="radio" name="kind" class="accent-brand" {value} bind:group={kind} />{t(label)}
          </label>
        {/each}
      </fieldset>
      {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
      <div class="flex justify-end gap-3">
        <button type="button" class="button-plain" onclick={() => (addingTo = undefined)}>{t('cancel')}</button>
        <button class="button" disabled={action.busy}>{t('create')}</button>
      </div>
    </form>
  </Dialog>
{:else if action.error}
  <p class="mb-4 text-red-700" role="alert">{action.error}</p>
{/if}

{#if course.chapters.length === 0}<p class="mb-4 text-stone-700">{t('no_chapters')}</p>{/if}
<ol class="space-y-5">
  {#each course.chapters as chapter, i (chapter.id)}
    <li class="rounded-lg border border-stone-300 bg-white">
      <div class="flex items-center gap-2 border-b border-stone-200 px-3 py-2">
        <input
          class="min-w-0 grow rounded-md px-2 py-1 font-semibold hover:bg-stone-100"
          aria-label={t('chapter_title')}
          maxlength="200"
          value={chapter.title}
          onchange={(e) => rename(i, e.currentTarget)}
        />
        {@render arrows(
          chapter.title,
          i > 0 && (() => moveChapter(i, -1)),
          i < course.chapters.length - 1 && (() => moveChapter(i, 1)),
        )}
        {#if chapter.lessons.length === 0}
          <button class="px-2 text-red-700" aria-label="{t('delete')}: {chapter.title}" onclick={() => save(copy().filter((_, x) => x !== i))}>×</button>
        {/if}
      </div>
      <ol class="divide-y divide-stone-200">
        {#each chapter.lessons as lesson, j (lesson.id)}
          <li class="flex items-center gap-2 px-3 py-1.5">
            <a class="min-w-0 grow px-2 py-1 text-brand-dark underline underline-offset-2" href="/courses/{course.id}/lessons/{lesson.id}">{lesson.title}</a>
            {@render arrows(
              lesson.title,
              (i > 0 || j > 0) && (() => moveLesson(i, j, -1)),
              (i < course.chapters.length - 1 || j < chapter.lessons.length - 1) && (() => moveLesson(i, j, 1)),
            )}
            <button class="px-2 text-red-700" aria-label="{t('delete')}: {lesson.title}" onclick={() => removeLesson(lesson.id, lesson.title)}>×</button>
          </li>
        {/each}
      </ol>
      <p class="px-5 py-3">
        <button class="link" onclick={() => ((title = ''), (addingTo = chapter.id))}>+ {t('add_lesson')}</button>
      </p>
    </li>
  {/each}
</ol>
<button
  class="button-plain mt-5"
  disabled={action.busy}
  onclick={() => save([...copy(), { id: null, title: t('new_chapter'), lessons: [] }])}>{t('add_chapter')}</button
>
