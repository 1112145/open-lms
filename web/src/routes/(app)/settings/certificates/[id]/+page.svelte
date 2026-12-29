<script lang="ts">
  import { untrack } from 'svelte';
  import { beforeNavigate, goto } from '$app/navigation';
  import { Action } from '#lib/action.svelte.ts';
  import { api, upload, type Block } from '#lib/api.ts';
  import Back from '#lib/Back.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';
  import Paper from './Paper.svelte';

  let { data }: PageProps = $props();

  const { id, samples } = untrack(() => data.template);
  let form = $state(untrack(() => ({ name: data.template.name, design: data.template.design })));
  let original = $state(untrack(() => JSON.stringify(form)));
  let dirty = $derived(JSON.stringify(form) !== original);
  let design = $derived(form.design);
  let selected = $state(-1);
  let block = $derived<Block | undefined>(design.blocks[selected]);
  let width = $derived(design.landscape ? 297 : 210);
  const action = new Action();
  const placeholders = ['name', 'course', 'date', 'expires', 'code'] as const;

  beforeNavigate((navigation) => {
    // Closing the tab makes the browser ask in its own words.
    if (dirty && (navigation.willUnload || !confirm(t('unsaved')))) navigation.cancel();
  });

  function submit(event: SubmitEvent) {
    event.preventDefault();
    action.run(async () => {
      await api('PUT', `/api/certificate-templates/${id}`, form);
      original = JSON.stringify(form);
    });
  }

  function remove() {
    if (!confirm(t('confirm_delete', { name: form.name }))) return;
    action.run(async () => {
      await api('DELETE', `/api/certificate-templates/${id}`);
      original = JSON.stringify(form);
      await goto('/settings/certificates');
    });
  }

  function add(changes: Partial<Block> & Pick<Block, 'kind'>) {
    design.blocks.push({ x: 20, y: 20, width: 100, text: '', font: '', bold: false, align: '', color: '', size: 0, picture: null, ...changes });
    selected = design.blocks.length - 1;
  }

  function choose(event: Event & { currentTarget: HTMLInputElement }, use: (file: string) => void) {
    const input = event.currentTarget;
    const file = input.files?.[0];
    if (!file) return;
    action.run(async () => use((await upload(file, () => {})).id)).finally(() => (input.value = ''));
  }

  /** Spreads the blocks over the page again when it is turned. */
  function turn() {
    const wider = design.landscape ? 297 / 210 : 210 / 297;
    const half = (value: number) => Math.round(value * 2) / 2;
    for (const b of design.blocks) {
      const center = (b.x + b.width / 2) * wider;
      if (b.kind === 'text') b.width = half(b.width * wider);
      b.x = Math.min(Math.max(half(center - b.width / 2), 0), Math.max(width - b.width, 0));
      b.y = half(b.y / wider);
    }
  }
</script>

<svelte:head><title>{form.name} · {brand.name}</title></svelte:head>

{#snippet pictureButton(label: string, use: (file: string) => void)}
  <label class="button-plain cursor-pointer has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-amber-400">
    {label}
    <input class="sr-only" type="file" accept="image/png,image/jpeg" disabled={action.busy} onchange={(e) => choose(e, use)} />
  </label>
{/snippet}

<div class="mt-6"><Back href="/settings/certificates" label={t('certificates')} /></div>
<form class="mt-4" onsubmit={submit}>
  <div class="flex flex-wrap items-end gap-x-4 gap-y-3">
    <label class="block grow">{t('template_name')}<input class="field" maxlength="200" required bind:value={form.name} /></label>
    <button class="button" disabled={action.busy || !dirty}>{t('save')}</button>
    {#if dirty}
      <span class="py-2 text-stone-600">{t('unsaved_changes')}</span>
    {:else}
      <a class="link py-2" href="/api/certificate-templates/{id}/sample" target="_blank">{t('sample_pdf')}</a>
    {/if}
  </div>
  {#if action.error}<p class="mt-3 text-red-700" role="alert">{action.error}</p>{/if}

  <div class="mt-6 grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]">
    <div class="min-w-0">
      <Paper bind:design={form.design} bind:selected sample={samples[design.locale]} />
      <p class="mt-2 text-sm text-stone-600">{t('drag_hint')}</p>
      <div class="mt-3 flex flex-wrap gap-3">
        <button
          type="button"
          class="button-plain"
          onclick={() => add({ kind: 'text', text: t('new_text'), font: 'sans', align: 'left', color: '#1c1917', size: 14 })}
          >{t('add_text')}</button
        >
        {@render pictureButton(t('add_picture'), (picture) => add({ kind: 'picture', picture, width: 40 }))}
        {#if !design.blocks.some((b) => b.kind === 'qr')}
          <button type="button" class="button-plain" onclick={() => add({ kind: 'qr', width: 30 })}>{t('add_qr_code')}</button>
        {/if}
      </div>
    </div>

    <div class="space-y-6">
      {#if block}
        <fieldset class="panel space-y-4 md:px-5">
          <legend class="float-left mb-3 w-full text-lg font-bold">{t(block.kind === 'text' ? 'text' : block.kind === 'picture' ? 'picture' : 'qr_code')}</legend>
          {#if block.kind === 'text'}
            <textarea class="field" rows="3" maxlength="1000" aria-label={t('text')} bind:value={block.text}></textarea>
            <div class="flex flex-wrap gap-1.5" role="group" aria-label={t('placeholders')}>
              {#each placeholders as name (name)}
                <button
                  type="button"
                  class="rounded bg-stone-200 px-2 py-0.5 text-sm hover:bg-stone-300"
                  onclick={() => (block!.text += `{${name}}`)}>{t(`placeholder_${name}`)}</button
                >
              {/each}
            </div>
            <div class="grid grid-cols-2 gap-3">
              <label class="block">{t('font')}
                <select class="field" bind:value={block.font}>
                  <option value="sans">Be Vietnam Pro</option>
                  <option value="serif">Trirong</option>
                </select>
              </label>
              <label class="block">{t('font_size')}
                <input class="field" type="number" min="5" max="100" step="any" required bind:value={block.size} />
              </label>
              <label class="block">{t('align')}
                <select class="field" bind:value={block.align}>
                  <option value="left">{t('align_left')}</option>
                  <option value="center">{t('align_center')}</option>
                  <option value="right">{t('align_right')}</option>
                </select>
              </label>
              <label class="block">{t('color')}
                <input class="mt-1.5 block h-12 w-full rounded-xl border border-stone-400 bg-white p-1" type="color" bind:value={block.color} />
              </label>
            </div>
            <label class="flex items-center gap-2"><input type="checkbox" class="size-4 accent-brand" bind:checked={block.bold} />{t('bold')}</label>
          {/if}
          <div class="grid grid-cols-3 gap-3" role="group" aria-label={t('position')}>
            <p class="col-span-3 -mb-2 text-sm text-stone-600">{t('position')}</p>
            <label class="block">{t('from_left')}
              <input class="field" type="number" min="0" max={width} step="any" required bind:value={block.x} />
            </label>
            <label class="block">{t('from_top')}
              <input class="field" type="number" min="0" max={design.landscape ? 210 : 297} step="any" required bind:value={block.y} />
            </label>
            <label class="block">{t('width')}
              <input class="field" type="number" min="1" max={width} step="any" required bind:value={block.width} />
            </label>
          </div>
          <button
            type="button"
            class="font-semibold text-red-700 underline-offset-2 hover:underline"
            onclick={() => (design.blocks.splice(selected, 1), (selected = -1))}>{t('remove')}</button
          >
        </fieldset>
      {/if}
      <fieldset class="panel space-y-4 md:px-5">
        <legend class="float-left mb-3 w-full text-lg font-bold">{t('page')}</legend>
        <label class="block">{t('orientation')}
          <select class="field" bind:value={design.landscape} onchange={turn}>
            <option value={true}>{t('landscape')}</option>
            <option value={false}>{t('portrait')}</option>
          </select>
        </label>
        <label class="block">{t('date_language')}
          <select class="field" bind:value={design.locale}>
            <option value="en">English: {samples.en.date}</option>
            <option value="vi">Tiếng Việt: {samples.vi.date}</option>
          </select>
        </label>
        <div class="flex items-center gap-3">
          <label class="flex items-center gap-2">
            <input
              type="checkbox"
              class="size-4 accent-brand"
              bind:checked={() => !!design.frame, (on) => (design.frame = on ? brand.color : '')}
            />{t('frame')}
          </label>
          {#if design.frame}
            <input
              class="h-8 w-12 rounded-xl border border-stone-400 bg-white p-0.5"
              type="color"
              aria-label={t('frame_color')}
              bind:value={design.frame}
            />
          {/if}
        </div>
        <div>
          <p class="font-semibold">{t('background')}</p>
          <div class="mt-2 flex flex-wrap items-center gap-4">
            {@render pictureButton(t('choose_picture'), (picture) => (design.background = picture))}
            {#if design.background}
              <button type="button" class="link" onclick={() => (design.background = null)}>{t('remove')}</button>
            {/if}
          </div>
          <p class="mt-2 text-sm text-stone-600">{t('background_hint')}</p>
        </div>
      </fieldset>
      <button type="button" class="font-semibold text-red-700 underline-offset-2 hover:underline" onclick={remove}>{t('delete_template')}</button>
    </div>
  </div>
</form>
