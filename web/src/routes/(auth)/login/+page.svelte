<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { api, errorText } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';

  let email = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    busy = true;
    error = '';
    try {
      await api('POST', '/api/auth/login', { email, password });
      await goto('/');
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>{t('sign_in')} · {brand.name}</title></svelte:head>

<h1 class="text-2xl font-semibold">{t('sign_in')}</h1>
{#if page.url.searchParams.has('saved')}
  <p class="mt-4 rounded-md bg-brand-soft p-3 text-brand-dark" role="status">{t('password_saved')}</p>
{/if}
<form class="mt-6 space-y-4" onsubmit={submit}>
  <label class="block">{t('email')}
    <input class="field" type="email" autocomplete="username" required bind:value={email} />
  </label>
  <label class="block">{t('password')}
    <input class="field" type="password" autocomplete="current-password" required bind:value={password} />
  </label>
  {#if error}<p class="text-red-700" role="alert">{error}</p>{/if}
  <button class="button w-full" disabled={busy}>{t(busy ? 'signing_in' : 'sign_in')}</button>
</form>
<p class="mt-4"><a class="link" href="/forgot-password">{t('forgot_password')}</a></p>
{#if brand.signup}<p class="mt-3">{t('no_account')} <a class="link" href="/sign-up">{t('sign_up')}</a></p>{/if}
