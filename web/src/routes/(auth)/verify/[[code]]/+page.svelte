<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { ApiError, errorText } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let code = $derived(page.params.code ?? '');
  let found = $derived(data.found);
  let expired = $derived(!!found?.expires_at && new Date(found.expires_at) < new Date());

  function submit(event: SubmitEvent) {
    event.preventDefault();
    goto(`/verify/${encodeURIComponent(code.trim())}`);
  }
</script>

<svelte:head><title>{t('verify')} · {brand.name}</title></svelte:head>

<h1 class="text-2xl font-semibold">{t('verify')}</h1>
{#if found}
  <div class="mt-6 rounded-lg border border-stone-300 bg-white p-5" role="status">
    <p class="font-semibold {expired ? 'text-red-700' : 'text-brand-dark'}">
      {expired ? t('expired_on', { date: formatDate(found.expires_at!) }) : `✓ ${t('certificate_valid')}`}
    </p>
    <p class="mt-4 text-xl font-semibold">{found.name}</p>
    <p class="mt-1">{found.course}</p>
    <p class="mt-4 text-sm text-stone-600">{t('issued_on', { date: formatDate(found.issued_at) })}</p>
    {#if found.expires_at && !expired}
      <p class="text-sm text-stone-600">{t('valid_until', { date: formatDate(found.expires_at) })}</p>
    {/if}
    <p class="text-sm text-stone-600">{t('certificate_code')}: {found.code}</p>
  </div>
{/if}
<form class="mt-6 space-y-4" onsubmit={submit}>
  <label class="block">{t('certificate_code')}
    <input class="field uppercase" required autocomplete="off" spellcheck="false" maxlength="30" bind:value={code} />
  </label>
  {#if data.failure}
    <p class="text-red-700" role="alert">
      {data.failure instanceof ApiError && data.failure.status === 404 ? t('certificate_unknown') : errorText(data.failure)}
    </p>
  {/if}
  <button class="{found ? 'button-plain' : 'button'} w-full">{t('verify_check')}</button>
</form>
