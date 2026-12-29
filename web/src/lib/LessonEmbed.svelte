<script lang="ts">
  import { t } from './i18n.svelte.ts';

  let { url, title }: { url: string; title: string } = $props();
</script>

<!-- YouTube refuses to play when the referring page is hidden completely. -->
<iframe
  class="aspect-video w-full rounded-xl border border-stone-300"
  src={url}
  {title}
  allow="fullscreen; picture-in-picture; encrypted-media"
  referrerpolicy="strict-origin-when-cross-origin"
  sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-presentation"
></iframe>
<p class="mt-2"><a class="link" href={url} target="_blank" rel="noreferrer">{t('open_new_tab')}</a></p>
