<script lang="ts">
  import { untrack } from 'svelte';
  import { beforeNavigate } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, upload, type Lesson } from '#lib/api.ts';
  import Back from '#lib/Back.svelte';
  import Editor from '#lib/Editor.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import LessonEmbed from '#lib/LessonEmbed.svelte';
  import ScreenRecorder from '#lib/ScreenRecorder.svelte';
  import LessonFile from '#lib/LessonFile.svelte';
  import type { PageProps } from './$types';
  import AssignmentEditor from './AssignmentEditor.svelte';
  import QuizEditor from './QuizEditor.svelte';
  import SubtitleEditor from './SubtitleEditor.svelte';
  import SurveyEditor from './SurveyEditor.svelte';

  let { data }: PageProps = $props();

  let form = $state(untrack(() => ({ ...data.lesson })));
  let original = $state(untrack(() => JSON.stringify(data.lesson)));
  let dirty = $derived(JSON.stringify(form) !== original);
  let saved = $state(false);
  let recording = $state(false);
  let percent = $state<number>();
  const action = new Action();
  let text = $derived(t(form.kind === 'page' ? 'lesson_text' : form.kind === 'assignment' ? 'instructions' : 'lesson_intro'));
  let playable = $derived(/^(video|audio)\//.test(form.file?.content_type ?? ''));
  let video = $derived(form.file?.content_type.startsWith('video/') ? form.file : null);

  beforeNavigate((navigation) => {
    // Closing the tab makes the browser ask in its own words.
    const busy = recording || dirty || percent !== undefined;
    if (busy && (navigation.willUnload || !confirm(t('unsaved')))) navigation.cancel();
  });

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    saved = await action.run(async () => {
      const { title, body, url, file, must_play, quiz, survey, assignment, subtitles } = form;
      const lesson = await api<Lesson>('PUT', `/api/courses/${data.courseId}/lessons/${form.id}`, {
        title,
        body,
        url,
        file_id: file?.id ?? null,
        must_play,
        ...(quiz && { quiz }),
        ...(survey && { survey }),
        ...(assignment && { assignment }),
        ...(subtitles && { subtitles }),
      });
      // The server may have cleaned the text or changed the address. The editor keeps its own
      // copy, so only what has been saved is remembered for it.
      form = { ...lesson, body };
      original = JSON.stringify(form);
    });
  }

  function choose(event: Event & { currentTarget: HTMLInputElement }) {
    const input = event.currentTarget;
    const file = input.files?.[0];
    if (!file) return;
    void attach(file);
    input.value = '';
  }

  function attach(file: File) {
    return action
      .run(async () => {
        form.file = await upload(file, (part) => (percent = Math.round(part * 100)));
      })
      .finally(() => {
        percent = undefined;
      });
  }
</script>

<svelte:head><title>{form.title} · {brand.name}</title></svelte:head>

<Back href="/courses/{data.courseId}" label={t('back_to_course')} />
<!-- The fields refer to this form by id, because the quiz editor contains a form of its own. -->
<form id="lesson" onsubmit={submit}></form>
<div class="panel max-w-4xl space-y-6">
  <label class="block">{t('lesson_title')}
    <input class="field text-lg font-bold" form="lesson" maxlength="200" required bind:value={form.title} />
  </label>

  {#if form.kind === 'file' || form.kind === 'scorm'}
    <div>
      <label class="button-plain cursor-pointer has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-amber-400">
        {t(form.file ? 'replace_file' : form.kind === 'scorm' ? 'scorm_upload' : 'choose_file')}
        <input class="sr-only" type="file" accept={form.kind === 'scorm' ? '.zip' : undefined} disabled={recording || action.busy} onchange={choose} />
      </label>
      {#if percent !== undefined}<span class="ml-3" role="status">{t('uploading', { percent })}</span>{/if}
    </div>
    {#if form.kind === 'file'}<ScreenRecorder disabled={action.busy} {attach} bind:busy={recording} />{/if}
    {#if form.kind === 'scorm'}<p>{form.file?.name ?? ''}</p>
    {:else if form.file}{#key form.file.id}<LessonFile file={form.file} subtitles={form.subtitles ?? []} />{/key}{/if}
    {#if video && (video.view === 'waiting' || video.view === 'failed')}
      <p class="text-sm text-stone-600">{t(`versions_${video.view}`)}</p>
    {/if}
    {#if playable}
      <label class="flex items-center gap-2">
        <input type="checkbox" class="size-4 accent-brand" bind:checked={form.must_play} />{t('must_play')}
      </label>
    {/if}
    {#if video}<SubtitleEditor bind:subtitles={() => form.subtitles ?? [], (list) => (form.subtitles = list)} />{/if}
  {:else if form.kind === 'cmi5'}
    <label class="block">{t('cmi5_course')}
      <input class="field" form="lesson" required inputmode="numeric" pattern="[1-9][0-9]*" bind:value={form.url} />
    </label>
  {:else if form.kind === 'embed'}
    <div>
      <label class="block">{t('page_address')}
        <input class="field" form="lesson" inputmode="url" placeholder="https://" aria-describedby="address-hint" bind:value={form.url} />
      </label>
      <p id="address-hint" class="mt-1 text-sm text-stone-600">{t('page_address_hint')}</p>
    </div>
    {#if !dirty && form.url}<LessonEmbed lesson={form} path="/api/courses/{data.courseId}/lessons/{form.id}" />{/if}
  {/if}

  {#if form.quiz}<QuizEditor courseId={data.courseId} bind:quiz={form.quiz} />{/if}
  {#if form.survey}<SurveyEditor bind:survey={form.survey} />{/if}

  <div>
    <p class="font-semibold">{text}</p>
    <Editor bind:html={form.body} label={text} />
  </div>
  {#if form.assignment}<AssignmentEditor bind:assignment={form.assignment} />{/if}

  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <div class="flex items-center gap-4">
    <button class="button" form="lesson" disabled={action.busy || recording}>{t('save')}</button>
    {#if saved && !dirty}<span class="text-brand-dark" role="status">{t('saved')}</span>{/if}
  </div>
</div>
