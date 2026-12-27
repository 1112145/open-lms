<script lang="ts">
  import { page } from '$app/state';
  import { t } from '#lib/i18n.svelte.ts';
  import Tabs from '#lib/Tabs.svelte';

  /** The top of the pages that are for everybody. */
  const tabs = [
    ['/', 'my_courses'],
    ['/calendar', 'calendar'],
    ['/announcements', 'announcements'],
  ] as const;
</script>

<h1 class="text-2xl font-semibold">{t('my_learning')}</h1>
<Tabs label={t('my_learning')} tabs={tabs.map(([href, label]) => ({ href, label: t(label), current: page.url.pathname === href }))} />
