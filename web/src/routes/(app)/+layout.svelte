<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { brand } from '#lib/brand.svelte.ts';
  import { api } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import LanguageSwitch from '#lib/LanguageSwitch.svelte';
  import type { LayoutProps } from './$types';

  let { children, data }: LayoutProps = $props();

  let links = $derived([
    { href: '/', label: t('my_courses') },
    ...(data.me.permissions.includes('courses.edit') ? [{ href: '/courses', label: t('courses') }] : []),
    ...(data.me.permissions.includes('groups.manage') ? [{ href: '/groups', label: t('groups') }] : []),
    ...(data.me.permissions.includes('users.manage') ? [{ href: '/users', label: t('users') }] : []),
    ...(data.me.permissions.includes('courses.edit') ? [{ href: '/reports', label: t('reports') }] : []),
    ...(data.me.permissions.includes('settings.manage') ? [{ href: '/settings', label: t('settings') }] : []),
  ]);

  const here = (href: string) =>
    href === '/' ? page.url.pathname === '/' : page.url.pathname.startsWith(href);

  async function signOut() {
    await api('POST', '/api/auth/logout');
    await goto('/login');
  }
</script>

<header class="border-b border-stone-300 bg-white">
  <div class="mx-auto flex max-w-5xl flex-wrap items-center gap-x-6 gap-y-3 px-4 py-3">
    <a href="/" class="flex items-center gap-2 font-semibold">
      <img src={brand.logo ?? '/favicon.svg'} alt="" class="h-7 w-auto max-w-40 object-contain" />{brand.name}
    </a>
    <nav class="flex flex-wrap gap-x-5 gap-y-1">
      {#each links as { href, label } (href)}
        <a
          {href}
          aria-current={here(href) ? 'page' : undefined}
          class={here(href) ? 'font-semibold text-brand-dark' : 'text-stone-700 hover:text-stone-900'}>{label}</a
        >
      {/each}
    </nav>
    <div class="flex flex-wrap items-center gap-x-5 gap-y-2 sm:ml-auto">
      <LanguageSwitch onchange={(locale) => api('PUT', '/api/me/locale', { locale })} />
      <span class="text-sm text-stone-600">{data.me.name}</span>
      <button class="text-sm underline underline-offset-2" onclick={signOut}>{t('sign_out')}</button>
    </div>
  </div>
</header>
<main class="mx-auto max-w-5xl px-4 py-8">{@render children()}</main>
