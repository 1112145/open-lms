<script lang="ts">
  import { api, type FileInfo } from './api.ts';
  import { t } from './i18n.svelte.ts';

  let { file, onended }: { file: FileInfo; onended?: () => void } = $props();
  let src = $derived(`/api/files/${file.id}`);
  let view = $derived(file.view);
  let pdf = $derived(view === 'pdf' ? `${src}/pdf` : file.content_type === 'application/pdf' ? src : '');

  // Word and PowerPoint files can be read here as soon as the server has made a PDF of them.
  $effect(() => {
    if (view !== 'waiting') return;
    const timer = setInterval(async () => {
      view = (await api<FileInfo>('GET', `${src}/info`).catch(() => file)).view;
    }, 2000);
    return () => clearInterval(timer);
  });
</script>

{#snippet original()}<a class="link wrap-anywhere" href={src} target="_blank">{t('download')}: {file.name}</a>{/snippet}

{#if file.content_type.startsWith('video/')}
  <!-- svelte-ignore a11y_media_has_caption (subtitles are planned for phase 2) -->
  <video class="max-h-[70dvh] w-full rounded-md bg-black" controls playsinline preload="metadata" {src} {onended}></video>
{:else if file.content_type.startsWith('audio/')}
  <audio class="w-full" controls preload="metadata" {src} {onended}></audio>
{:else if file.content_type.startsWith('image/') && file.content_type !== 'image/svg+xml'}
  <img class="max-w-full rounded-md" {src} alt={file.name} />
{:else if pdf}
  <iframe class="hidden h-[75dvh] w-full rounded-md border border-stone-300 sm:block" loading="lazy" src={pdf} title={file.name}></iframe>
  <p class="mt-2 hidden flex-wrap gap-x-6 gap-y-1 sm:flex">
    <a class="link wrap-anywhere" href={pdf} target="_blank">{t('open_new_tab')}{#if pdf === src}: {file.name}{/if}</a>
    {#if pdf !== src}{@render original()}{/if}
  </p>
  <!-- Phones often cannot show a PDF inside a page, so there it opens on its own. -->
  <div class="rounded-md border border-stone-300 bg-white p-4 sm:hidden">
    <p class="font-medium wrap-anywhere">{file.name}</p>
    <a class="button mt-3 w-full" href={pdf} target="_blank">{t('open_file')}</a>
    {#if pdf !== src}<p class="mt-3">{@render original()}</p>{/if}
  </div>
{:else}
  {#if view === 'waiting'}
    <p class="mb-2 text-stone-700" role="status">{t('document_waiting')}</p>
  {:else if view === 'failed'}
    <p class="mb-2 text-stone-700">{t('document_failed')}</p>
  {/if}
  <p>{@render original()}</p>
{/if}
