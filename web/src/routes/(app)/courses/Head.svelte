<script lang="ts">
  import { page } from '$app/state';
  import { t } from '#lib/i18n.svelte.ts';
  import Tabs from '#lib/Tabs.svelte';

  /** The top of the list of courses and of the list of learning paths. */
  let { create, oncreate }: { create: string; oncreate: () => void } = $props();

  const tabs = [
    ['/courses', 'courses'],
    ['/paths', 'paths'],
  ] as const;
</script>

<div class="flex items-center justify-between gap-4">
  <h1 class="text-2xl font-semibold">{t('courses')}</h1>
  <button class="button" onclick={oncreate}>{create}</button>
</div>
<Tabs label={t('courses')} tabs={tabs.map(([href, label]) => ({ href, label: t(label), current: page.url.pathname === href }))} />
