<script lang="ts">
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();
</script>

<svelte:head><title>{data.course.title} · {brand.name}</title></svelte:head>

<p><a class="link" href="/">← {t('my_courses')}</a></p>
<h1 class="mt-2 text-2xl font-semibold">{data.course.title}</h1>
<p class="mt-2 max-w-prose whitespace-pre-line text-stone-700">{data.course.description}</p>
<h2 class="mt-6 font-semibold">{t('complete_first')}</h2>
<ul class="mt-3 max-w-prose divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
  {#each data.course.waits_for as course (course.id)}
    <li class="px-4 py-3"><a class="link" href="/learn/{course.id}">{course.title}</a></li>
  {/each}
</ul>
