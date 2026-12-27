<script lang="ts">
  import { t } from './i18n.svelte.ts';

  /** Opens the PDF file. "of" tells screen readers which certificate it is. */
  let { code, of }: { code: string; of: string } = $props();
</script>

<a class="link whitespace-nowrap" href="/api/certificates/{code}/pdf" target="_blank" aria-label="{t('certificate')}: {of}">{t('certificate')}</a>
