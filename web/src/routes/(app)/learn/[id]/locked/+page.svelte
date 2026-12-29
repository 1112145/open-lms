<script lang="ts">
  import { brand } from '#lib/brand.svelte.ts';
  import Back from '#lib/Back.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();
</script>

<svelte:head><title>{data.course.title} · {brand.name}</title></svelte:head>

<Back href="/" label={t('my_courses')} />
<h1 class="mt-2 page-title">{data.course.title}</h1>
<p class="mt-2 max-w-prose whitespace-pre-line text-stone-700">{data.course.description}</p>
<h2 class="mt-6 font-semibold">{t('complete_first')}</h2>
<ul class="card mt-3 max-w-prose divide-y divide-stone-200">
  {#each data.course.waits_for as course (course.id)}
    <li class="px-5 py-3.5"><a class="link" href="/learn/{course.id}">{course.title}</a></li>
  {/each}
</ul>
