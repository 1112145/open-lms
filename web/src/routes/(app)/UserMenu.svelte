<script lang="ts">
  import { goto } from '$app/navigation';
  import { api, type Me } from '#lib/api.ts';
  import Avatar from '#lib/Avatar.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import LanguageSwitch from '#lib/LanguageSwitch.svelte';

  let { me }: { me: Me } = $props();

  let open = $state(false);
  let menu = $state<HTMLElement>();
  let links = $derived([
    ...(me.has_certificates ? [{ href: '/certificates', label: t('my_certificates') }] : []),
    ...(brand.assistants ? [{ href: '/assistants', label: t('ai_assistants') }] : []),
    { href: '/device', label: t('mobile_reader') },
    { href: '/guide', label: t('guide') },
  ]);
  const item = 'flex min-h-10 w-full items-center rounded-lg px-3 text-sm font-medium hover:bg-stone-100';

  async function signOut() {
    await api('POST', '/api/auth/logout');
    await goto('/login');
  }
</script>

<svelte:window
  onclick={(e) => !menu?.contains(e.target as Node) && (open = false)}
  onkeydown={(e) => e.key === 'Escape' && (open = false)}
/>

<!-- On a phone the menu opens below the button, and in the sidebar above it. -->
<div class="relative md:mt-auto md:flex md:flex-col-reverse md:gap-2" bind:this={menu}>
  <button
    class="flex min-h-11 items-center gap-2.5 rounded-xl text-left md:min-h-13 md:w-full md:border md:border-[#2b5b53] md:px-2.5 md:py-2 md:hover:bg-pine-700"
    aria-label="{t('account')}: {me.name}"
    aria-expanded={open}
    onclick={() => (open = !open)}
  >
    <Avatar name={me.name} look="size-11 bg-pine-100 text-pine-900 md:size-[34px] md:text-[0.8125rem]" />
    <span class="hidden min-w-0 grow md:block">
      <span class="block truncate text-sm font-semibold">{me.name}</span>
      <span class="block truncate text-xs text-pine-200">{t(me.role)}</span>
    </span>
    <span class="hidden text-pine-200 md:block"><Icon name="expand" size="size-4" /></span>
  </button>
  {#if open}
    <div class="absolute right-0 z-20 mt-2 w-56 rounded-xl bg-white p-1.5 text-stone-900 shadow-lg md:static md:mt-0 md:w-full">
      <p class="px-3 pt-1.5 pb-2 text-sm font-semibold wrap-anywhere md:hidden">{me.name}</p>
      {#each links as { href, label } (href)}
        <a class={item} {href} onclick={() => (open = false)}>{label}</a>
      {/each}
      <div class="px-3 py-1.5"><LanguageSwitch onchange={(locale) => api('PUT', '/api/me/locale', { locale })} /></div>
      <button class={item} onclick={signOut}>{t('sign_out')}</button>
    </div>
  {/if}
</div>
