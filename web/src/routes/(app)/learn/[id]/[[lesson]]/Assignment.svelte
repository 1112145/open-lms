<script lang="ts">
  import { untrack } from 'svelte';
  import { beforeNavigate, invalidateAll } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, ApiError, upload, type MyAssignment, type WorkFile } from '#lib/api.ts';
  import { formatSize, formatTime, t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import WorkContent from '#lib/WorkContent.svelte';
  import WorkGrade from '#lib/WorkGrade.svelte';

  let { path, assignment }: { path: string; assignment: MyAssignment } = $props();

  let latest = $derived(assignment.work[0]);
  let waiting = $derived(!!latest && !latest.graded_at);
  let failed = $derived(!!latest?.graded_at && !latest.passed);
  // Work that did not pass is corrected above, so all of it is listed as earlier work.
  let earlier = $derived(assignment.work.slice(failed ? 0 : 1));

  /** What the form starts with. Files of graded work stay with it. */
  const start = (): { text: string; files: WorkFile[] } => ({
    text: latest?.text ?? '',
    files: waiting ? [...latest!.files] : [],
  });
  let form = $state(untrack(start));
  let changing = $state(false);
  let uploading = $state<{ name: string; percent: number }>();
  const action = new Action();
  let empty = $derived(!(assignment.text && form.text.trim()) && !(assignment.files && form.files.length));

  beforeNavigate((navigation) => {
    if (!uploading && JSON.stringify(form) === JSON.stringify(start())) return;
    // Closing the tab makes the browser ask in its own words.
    if (navigation.willUnload || !confirm(t('unsaved'))) navigation.cancel();
  });

  function reset() {
    form = start();
    changing = false;
  }

  function choose(event: Event & { currentTarget: HTMLInputElement }) {
    const input = event.currentTarget;
    const files = [...(input.files ?? [])];
    action
      .run(async () => {
        if (form.files.length + files.length > 10) throw new ApiError(0, 'too_many_files');
        for (const file of files) {
          const { name, size } = file;
          uploading = { name, percent: 0 };
          const saved = await upload(file, (part) => (uploading = { name, percent: Math.round(part * 100) }), `${path}/files`);
          form.files.push({ ...saved, size });
        }
      })
      .finally(() => {
        uploading = undefined;
        input.value = '';
      });
  }

  function submit(event: SubmitEvent) {
    event.preventDefault();
    void action.run(async () => {
      await api('PUT', `${path}/submission`, {
        text: assignment.text ? form.text : '',
        file_ids: assignment.files ? form.files.map((f) => f.id) : [],
      });
      await invalidateAll();
      reset();
      scrollTo({ top: 0 });
    });
  }
</script>

{#if latest && !changing}
  <div class="mb-5 space-y-5" role="status">
    {#if waiting}
      <p class="rounded-xl bg-brand-soft p-4 text-brand-dark">{t('work_sent', { time: formatTime(latest.submitted_at) })}</p>
    {:else}
      <WorkGrade work={latest} />
    {/if}
  </div>
{/if}

{#if latest && !failed && !changing}
  <div class="box p-5"><WorkContent work={latest} /></div>
  {#if waiting}<button class="button-plain mt-4" onclick={() => (changing = true)}>{t('change_work')}</button>{/if}
{:else}
  <form class="space-y-5" onsubmit={submit}>
    <p class="text-stone-700">{t('quiz_pass', { score: assignment.pass_score })}</p>
    {#if assignment.text}
      <label class="block">{t('work_text')}
        <textarea class="field" rows="10" maxlength="50000" required={!assignment.files} bind:value={form.text}></textarea>
      </label>
    {/if}
    {#if assignment.files}
      <div>
        {#if form.files.length}
          <ul class="box mb-3 divide-y divide-stone-200">
            {#each form.files as file (file.id)}
              <li class="flex items-center gap-3 px-4 py-2">
                <span class="min-w-0 grow wrap-anywhere">{file.name} <span class="text-sm text-stone-600">{formatSize(file.size)}</span></span>
                <button
                  type="button"
                  class="button-icon text-red-700"
                  aria-label="{t('remove')}: {file.name}"
                  onclick={() => (form.files = form.files.filter((f) => f.id !== file.id))}><Icon name="close" /></button
                >
              </li>
            {/each}
          </ul>
        {/if}
        <label class="button-plain cursor-pointer has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-amber-400">
          {t('add_files')}
          <input class="sr-only" type="file" multiple disabled={action.busy} onchange={choose} />
        </label>
        {#if uploading}
          <span class="ml-3 wrap-anywhere" role="status">{uploading.name} · {t('uploading', { percent: uploading.percent })}</span>
        {/if}
      </div>
    {/if}
    {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
    <div class="flex gap-3">
      <button class="button" disabled={action.busy || empty}>{t(latest ? 'hand_in_again' : 'hand_in')}</button>
      {#if changing}<button type="button" class="button-plain" disabled={action.busy} onclick={reset}>{t('cancel')}</button>{/if}
    </div>
  </form>
{/if}

{#if earlier.length}
  <details class="mt-8">
    <summary class="font-semibold">{t('earlier_work', { count: earlier.length })}</summary>
    <ol class="mt-3 space-y-4">
      {#each earlier as work (work.id)}
        <li class="box space-y-4 p-5">
          <p class="text-sm text-stone-600">{t('work_time', { time: formatTime(work.submitted_at) })}</p>
          <WorkContent {work} />
          <WorkGrade {work} />
        </li>
      {/each}
    </ol>
  </details>
{/if}
