<script lang="ts">
  import { page } from '$app/state';
  import { t } from '#lib/i18n.svelte.ts';
  import Tabs from '#lib/Tabs.svelte';
  import type { LayoutProps } from './$types';

  let { children }: LayoutProps = $props();

  let tabs = $derived(
    [
      { href: '/settings', label: t('general') },
      { href: '/settings/sign-up', label: t('sign_up_tab') },
      { href: '/settings/reminders', label: t('reminders') },
      { href: '/settings/automation', label: t('automation') },
      { href: '/settings/certificates', label: t('certificates') },
      { href: '/settings/roles', label: t('custom_roles') },
      { href: '/settings/assistants', label: t('ai_assistants') },
      { href: '/settings/keys', label: t('api_keys') },
    ].map((tab) => ({ ...tab, current: tab.href === page.url.pathname.split('/', 3).join('/') })),
  );
</script>

<h1 class="page-title">{t('settings')}</h1>
<div class="mt-6"><Tabs label={t('settings')} {tabs} /></div>
{@render children()}
