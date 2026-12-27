<script lang="ts">
  import type { Block, CertificateDesign } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';

  /** The certificate as it will be printed, where blocks can be dragged around. */
  let { design = $bindable(), sample, selected = $bindable() }: { design: CertificateDesign; sample: Record<string, string>; selected: number } =
    $props();

  let paper: HTMLElement;
  let width = $derived(design.landscape ? 297 : 210);
  let height = $derived(design.landscape ? 210 : 297);

  const fill = (text: string) => text.replace(/\{(\w+)\}/g, (all, name) => sample[name] ?? all);
  const file = (id: string) => `/api/files/${id}`;

  function place(block: Block, x: number, y: number) {
    const within = (value: number, max: number) => Math.round(Math.min(Math.max(value, 0), max) * 2) / 2;
    const center = (width - block.width) / 2;
    block.x = Math.abs(x - center) < 2 ? center : within(x, width - block.width);
    block.y = within(y, height - 5);
  }

  function grab(event: PointerEvent & { currentTarget: HTMLElement }, block: Block, index: number) {
    selected = index;
    const { x, y } = block;
    const mm = width / paper.clientWidth;
    const target = event.currentTarget;
    target.setPointerCapture(event.pointerId);
    target.onpointermove = (e) => place(block, x + (e.clientX - event.clientX) * mm, y + (e.clientY - event.clientY) * mm);
    target.onlostpointercapture = () => (target.onpointermove = null);
  }

  function nudge(event: KeyboardEvent, block: Block) {
    const step = { ArrowLeft: { x: -1, y: 0 }, ArrowRight: { x: 1, y: 0 }, ArrowUp: { x: 0, y: -1 }, ArrowDown: { x: 0, y: 1 } }[event.key];
    if (!step) return;
    event.preventDefault();
    block.x = Math.min(Math.max(block.x + step.x, 0), width - block.width);
    block.y = Math.min(Math.max(block.y + step.y, 0), height - 5);
  }
</script>

<div
  bind:this={paper}
  class="paper relative overflow-hidden border border-stone-300 bg-white shadow-sm"
  style="aspect-ratio: {width} / {height}; --mm: calc(100cqw / {width})"
>
  {#if design.background}<img src={file(design.background)} alt="" class="absolute inset-0 size-full" />{/if}
  {#if design.frame}
    {#each [[7.5, 1], [10.35, 0.3]] as [inset, line] (inset)}
      <div
        class="absolute border-solid"
        style="inset: calc({inset} * var(--mm)); border-width: calc({line} * var(--mm)); border-color: {design.frame}"
      ></div>
    {/each}
  {/if}
  {#each design.blocks as block, i (i)}
    <button
      type="button"
      class="absolute touch-none cursor-move {i === selected ? 'outline-2 outline-brand' : 'hover:outline hover:outline-stone-400'}"
      style="left: calc({block.x} * var(--mm)); top: calc({block.y} * var(--mm)); width: calc({block.width} * var(--mm))"
      aria-pressed={i === selected}
      onpointerdown={(e) => grab(e, block, i)}
      onfocus={() => (selected = i)}
      onkeydown={(e) => nudge(e, block)}
    >
      {#if block.kind === 'text'}
        <span
          class="block whitespace-pre-line"
          style="font: {block.bold ? 700 : 400} calc({block.size * 0.35278} * var(--mm)) / 1.3 certificate-{block.font}; color: {block.color}; text-align: {block.align}"
          >{fill(block.text) || '…'}</span
        >
      {:else if block.kind === 'picture'}
        <img src={file(block.picture!)} alt={t('picture')} class="w-full" draggable="false" />
      {:else}
        <span class="qr block aspect-square"><span class="sr-only">{t('qr_code')}</span></span>
      {/if}
    </button>
  {/each}
</div>

<style>
  .paper {
    container-type: inline-size;
    font-kerning: none;
  }
  /* Stands for the QR code, which is different on each certificate. */
  .qr {
    padding: 10%;
    background: repeating-conic-gradient(#1c1917 0 25%, #fff 0 50%) 0 0 / 10% 10% content-box;
  }
  @font-face {
    font-family: certificate-sans;
    src: url('/api/certificate-fonts/sans');
  }
  @font-face {
    font-family: certificate-sans;
    font-weight: 700;
    src: url('/api/certificate-fonts/sans-bold');
  }
  @font-face {
    font-family: certificate-serif;
    src: url('/api/certificate-fonts/serif');
  }
  @font-face {
    font-family: certificate-serif;
    font-weight: 700;
    src: url('/api/certificate-fonts/serif-bold');
  }
</style>
