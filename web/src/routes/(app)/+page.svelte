<script lang="ts">
  import { t } from '#lib/i18n.svelte.ts';
</script>

<svelte:head><title>{t('my_courses')} · Open LMS</title></svelte:head>

<h1 class="text-2xl font-semibold">{t('my_courses')}</h1>
<div class="mt-6 rounded-lg border border-dashed border-stone-400 px-6 py-14 text-center">
  <p class="font-medium">{t('no_courses')}</p>
  <p class="mt-1 text-stone-600">{t('no_courses_hint')}</p>
</div>
