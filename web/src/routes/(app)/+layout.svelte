<script lang="ts">
  import { afterNavigate } from '$app/navigation';
  import { page } from '$app/state';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon, { type IconName } from '#lib/Icon.svelte';
  import Logo from '#lib/Logo.svelte';
  import type { LayoutProps } from './$types';
  import UserMenu from './UserMenu.svelte';

  let { children, data }: LayoutProps = $props();

  let links = $derived.by(() => {
    const { me } = data;
    const all: { href: string; label: string; icon: IconName; show: boolean }[] = [
      { href: '/', label: t('my_learning'), icon: 'learning', show: true },
      { href: '/team', label: t('my_team'), icon: 'team', show: me.has_team },
      { href: '/courses', label: t('courses'), icon: 'course', show: me.permissions.includes('courses.edit') },
      { href: '/groups', label: t('groups'), icon: 'group', show: me.permissions.includes('groups.manage') },
      { href: '/users', label: t('users'), icon: 'user', show: me.permissions.includes('users.manage') },
      { href: '/reports', label: t('reports'), icon: 'report', show: me.permissions.includes('courses.edit') },
      { href: '/settings', label: t('settings'), icon: 'settings', show: me.permissions.includes('settings.manage') },
    ];
    return all.filter((l) => l.show);
  });

  function here(href: string): boolean {
    const path = page.url.pathname;
    if (href === '/') return ['/', '/calendar', '/announcements'].includes(path) || path.startsWith('/announcements/') || path.startsWith('/learn/');
    // Learning paths are a tab next to the courses.
    return path.startsWith(href) || (href === '/courses' && path.startsWith('/paths'));
  }

  /** Only phones hide the navigation. */
  let open = $state(false);
  afterNavigate(() => (open = false));
</script>

<div class="md:flex">
  <header
    class="flex flex-wrap items-center gap-x-1 bg-pine-600 px-5 py-2.5 text-white md:sticky md:top-0 md:h-dvh md:w-58 md:shrink-0 md:flex-col md:flex-nowrap md:items-stretch md:gap-6 md:overflow-y-auto md:bg-pine-900 md:px-3.5 md:py-5"
  >
    <a href="/" class="mr-auto flex min-h-11 min-w-0 items-center gap-2.5 text-[1.0625rem] font-bold md:mr-0 md:px-1.5">
      <Logo /><span class="min-w-0 wrap-anywhere">{brand.name}</span>
    </a>
    {#if links.length > 1}
      <button
        class="flex size-11 items-center justify-center rounded-xl hover:bg-pine-700 md:hidden"
        aria-label={t('menu')}
        aria-expanded={open}
        onclick={() => (open = !open)}><Icon name={open ? 'close' : 'menu'} size="size-6" /></button
      >
    {/if}
    <nav class="order-last w-full gap-1 pt-3 pb-1 md:order-none md:grid md:p-0 {open ? 'grid' : 'hidden'}">
      {#each links as { href, label, icon } (href)}
        <a
          {href}
          aria-current={here(href) ? 'page' : undefined}
          class="flex min-h-11 items-center gap-3 rounded-[10px] px-3 {here(href)
            ? 'bg-white font-semibold text-pine-900'
            : 'font-medium text-pine-50 hover:bg-pine-700'}"><Icon name={icon} size="size-5" weight={1.8} />{label}</a
        >
      {/each}
    </nav>
    <UserMenu me={data.me} />
  </header>
  <!-- The space at the end is for the bar at the bottom of phones, see Head.svelte. -->
  <main class="min-w-0 grow px-5 pt-7 pb-12 max-md:has-[[data-bar]]:pb-28 md:px-[clamp(1.25rem,3.5vw,3rem)] md:pt-9">
    <div class="mx-auto max-w-[88rem]">{@render children()}</div>
  </main>
</div>
