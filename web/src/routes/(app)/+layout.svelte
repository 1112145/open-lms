<script lang="ts">
  import { page } from '$app/state';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import type { LayoutProps } from './$types';
  import UserMenu from './UserMenu.svelte';

  let { children, data }: LayoutProps = $props();

  let links = $derived([
    { href: '/', label: t('my_learning') },
    ...(data.me.has_team ? [{ href: '/team', label: t('my_team') }] : []),
    ...(data.me.permissions.includes('courses.edit') ? [{ href: '/courses', label: t('courses') }] : []),
    ...(data.me.permissions.includes('groups.manage') ? [{ href: '/groups', label: t('groups') }] : []),
    ...(data.me.permissions.includes('users.manage') ? [{ href: '/users', label: t('users') }] : []),
    ...(data.me.permissions.includes('courses.edit') ? [{ href: '/reports', label: t('reports') }] : []),
    ...(data.me.permissions.includes('settings.manage') ? [{ href: '/settings', label: t('settings') }] : []),
  ]);

  function here(href: string): boolean {
    const path = page.url.pathname;
    if (href === '/') return ['/', '/calendar', '/announcements'].includes(path) || path.startsWith('/announcements/');
    // Learning paths are a tab next to the courses.
    return path.startsWith(href) || (href === '/courses' && path.startsWith('/paths'));
  }
</script>

<header class="border-b border-stone-300 bg-white">
  <div class="mx-auto flex max-w-5xl flex-wrap items-center gap-x-6 gap-y-3 px-4 py-3">
    <a href="/" class="flex items-center gap-2 font-semibold">
      <img src={brand.logo ?? '/favicon.svg'} alt="" class="h-7 w-auto max-w-40 object-contain" />{brand.name}
    </a>
    <nav class="order-last flex w-full flex-wrap gap-x-5 gap-y-1 md:order-none md:w-auto">
      {#each links as { href, label } (href)}
        <a
          {href}
          aria-current={here(href) ? 'page' : undefined}
          class={here(href) ? 'font-semibold text-brand-dark' : 'text-stone-700 hover:text-stone-900'}>{label}</a
        >
      {/each}
    </nav>
    <div class="ml-auto"><UserMenu me={data.me} /></div>
  </div>
</header>
<main class="mx-auto max-w-5xl px-4 py-8">{@render children()}</main>
