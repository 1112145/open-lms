<script lang="ts">
  import type { Work } from './api.ts';
  import { formatSize } from './i18n.svelte.ts';
  import LessonFile from './LessonFile.svelte';

  /** With preview, pictures and recordings can be seen on the page. */
  let { work, preview = false }: { work: Work; preview?: boolean } = $props();
</script>

<div class="space-y-4">
  {#if work.text}<p class="max-w-prose whitespace-pre-wrap wrap-anywhere">{work.text}</p>{/if}
  {#if work.files.length}
    <ul class={preview ? 'space-y-5' : 'space-y-1'}>
      {#each work.files as file (file.id)}
        <li>
          {#if preview && /^(image|video|audio)\//.test(file.content_type)}<LessonFile {file} />{/if}
          <a class="link wrap-anywhere" href="/api/files/{file.id}" target="_blank">{file.name}</a>
          <span class="text-sm text-stone-600">{formatSize(file.size)}</span>
        </li>
      {/each}
    </ul>
  {/if}
</div>
