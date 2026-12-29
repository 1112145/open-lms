<script lang="ts">
  import { page } from '$app/state';
  import type { CurrentAnnouncement } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import Tabs from '#lib/Tabs.svelte';

  /** The top of the pages that are for everybody. A phone leaves out the title when a course takes its place. */
  let { news, course = false }: { news: CurrentAnnouncement[]; course?: boolean } = $props();

  const pages = [
    { href: '/', label: 'my_courses', short: 'courses', icon: 'course' },
    { href: '/calendar', label: 'calendar', short: 'calendar', icon: 'calendar' },
    { href: '/announcements', label: 'announcements', short: 'announcements', icon: 'bell' },
  ] as const;
  let tabs = $derived(
    pages.map((p) => ({
      ...p,
      label: t(p.label),
      current: page.url.pathname === p.href,
      count: p.href === '/announcements' ? news.length : 0,
    })),
  );
</script>

<div class="flex flex-wrap items-center justify-between gap-x-6 gap-y-4">
  <h1 class="page-title {course ? 'sr-only md:not-sr-only' : ''}">{t('my_learning')}</h1>
  <div class="hidden md:block"><Tabs label={t('my_learning')} {tabs} /></div>
</div>
<nav data-bar class="fixed inset-x-0 bottom-0 z-10 flex border-t border-stone-200 bg-white md:hidden" aria-label={t('my_learning')}>
  {#each tabs as { href, label, short, icon, current, count } (href)}
    <a
      {href}
      aria-label={label}
      aria-current={current ? 'page' : undefined}
      class="flex min-h-16 flex-1 flex-col items-center justify-center gap-1 text-[0.8125rem] {current ? 'font-bold text-pine-600' : 'font-medium text-stone-600'}"
    >
      <span class="relative">
        <Icon name={icon} size="size-[23px]" weight={1.8} />
        {#if count}
          <span class="absolute -top-1.5 left-3.5 min-w-[18px] rounded-full bg-amber-400 px-1 text-center text-[0.6875rem] leading-[18px] font-bold text-stone-900">{count}</span>
        {/if}
      </span>
      {t(short)}
    </a>
  {/each}
</nav>
