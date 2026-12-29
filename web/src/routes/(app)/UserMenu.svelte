<script lang="ts">
  import { goto } from '$app/navigation';
  import { api, type Me } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import LanguageSwitch from '#lib/LanguageSwitch.svelte';

  let { me }: { me: Me } = $props();

  let open = $state(false);
  let menu = $state<HTMLElement>();

  async function signOut() {
    await api('POST', '/api/auth/logout');
    await goto('/login');
  }
</script>

<svelte:window
  onclick={(e) => !menu?.contains(e.target as Node) && (open = false)}
  onkeydown={(e) => e.key === 'Escape' && (open = false)}
/>

<div class="relative" bind:this={menu}>
  <button
    class="flex items-center gap-1.5 text-stone-700 hover:text-stone-900"
    aria-label="{t('account')}: {me.name}"
    aria-expanded={open}
    onclick={() => (open = !open)}
  >
    <span class="max-w-40 truncate">{me.name}</span>
    <svg class="size-3 shrink-0" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m2 4 4 4 4-4" /></svg>
  </button>
  {#if open}
    <div class="absolute right-0 z-10 mt-2 w-52 space-y-3 rounded-lg border border-stone-300 bg-white p-4 shadow-lg">
      {#if me.has_certificates}
        <a class="block text-sm underline underline-offset-2" href="/certificates" onclick={() => (open = false)}>{t('my_certificates')}</a>
      {/if}
      <a class="block text-sm underline underline-offset-2" href="/device" onclick={() => (open = false)}>{t('mobile_reader')}</a>
      <a class="block text-sm underline underline-offset-2" href="/guide" onclick={() => (open = false)}>{t('guide')}</a>
      <LanguageSwitch onchange={(locale) => api('PUT', '/api/me/locale', { locale })} />
      <button class="text-sm underline underline-offset-2" onclick={signOut}>{t('sign_out')}</button>
    </div>
  {/if}
</div>
