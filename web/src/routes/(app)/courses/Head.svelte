<script lang="ts">
  import type { Snippet } from 'svelte';
  import { page } from '$app/state';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import Tabs from '#lib/Tabs.svelte';

  /** The top of the list of courses and of the list of learning paths. */
  let { create, oncreate, children }: { create: string; oncreate: () => void; children?: Snippet } = $props();

  const tabs = [
    ['/courses', 'courses'],
    ['/paths', 'paths'],
  ] as const;
</script>

<div class="flex flex-wrap items-center justify-between gap-4">
  <h1 class="page-title">{t('courses')}</h1>
  <button class="button" onclick={oncreate}><Icon name="plus" weight={2.2} />{create}</button>
</div>
<div class="mt-6 flex flex-wrap items-center justify-between gap-4">
  <Tabs label={t('courses')} tabs={tabs.map(([href, label]) => ({ href, label: t(label), current: page.url.pathname === href }))} />
  {@render children?.()}
</div>
