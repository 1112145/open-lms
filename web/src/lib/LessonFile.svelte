<script lang="ts">
  import type { FileInfo } from './api.ts';
  import { t } from './i18n.svelte.ts';

  let { file, onended }: { file: FileInfo; onended?: () => void } = $props();
  let src = $derived(`/api/files/${file.id}`);
</script>

{#if file.content_type.startsWith('video/')}
  <!-- svelte-ignore a11y_media_has_caption (subtitles are planned for phase 2) -->
  <video class="max-h-[70dvh] w-full rounded-md bg-black" controls playsinline preload="metadata" {src} {onended}></video>
{:else if file.content_type.startsWith('audio/')}
  <audio class="w-full" controls preload="metadata" {src} {onended}></audio>
{:else if file.content_type.startsWith('image/') && file.content_type !== 'image/svg+xml'}
  <img class="max-w-full rounded-md" {src} alt={file.name} />
{:else if file.content_type === 'application/pdf'}
  <iframe class="hidden h-[75dvh] w-full rounded-md border border-stone-300 sm:block" {src} title={file.name}></iframe>
  <p class="mt-2 hidden sm:block"><a class="link" href={src} target="_blank">{t('open_new_tab')}: {file.name}</a></p>
  <!-- Phones often cannot show a PDF inside a page, so there it opens on its own. -->
  <div class="rounded-md border border-stone-300 bg-white p-4 sm:hidden">
    <p class="font-medium wrap-anywhere">{file.name}</p>
    <a class="button mt-3 w-full" href={src} target="_blank">{t('open_file')}</a>
  </div>
{:else}
  <p><a class="link" href={src} target="_blank">{t('download')}: {file.name}</a></p>
{/if}
