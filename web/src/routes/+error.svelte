<script lang="ts">
  import { page } from '$app/state';
  import { t } from '#lib/i18n.svelte.ts';
</script>

<main class="mx-auto max-w-md px-4 py-24 text-center">
  <h1 class="text-2xl font-semibold">{t(page.status === 404 ? 'not_found_title' : 'error_title')}</h1>
  <p class="mt-6"><a class="link" href="/">{t('go_home')}</a></p>
</main>
