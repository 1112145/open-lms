<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import SignIn from '../SignIn.svelte';
</script>

<svelte:head><title>{t('sign_in')} · {brand.name}</title></svelte:head>

<h1 class="page-title">{t('sign_in')}</h1>
{#if page.url.searchParams.has('saved')}
  <p class="mt-4 rounded-xl bg-brand-soft p-3 text-brand-dark" role="status">{t('password_saved')}</p>
{/if}
<SignIn done={() => goto('/')} />
<p class="mt-4"><a class="link" href="/forgot-password">{t('forgot_password')}</a></p>
{#if brand.signup}<p class="mt-3">{t('no_account')} <a class="link" href="/sign-up">{t('sign_up')}</a></p>{/if}
