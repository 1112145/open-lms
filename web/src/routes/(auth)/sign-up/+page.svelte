<script lang="ts">
  import { api, errorText } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { i18n, t } from '#lib/i18n.svelte.ts';
  import Providers from '../Providers.svelte';

  let name = $state('');
  let email = $state('');
  let error = $state('');
  let busy = $state(false);
  let sent = $state(false);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    busy = true;
    error = '';
    try {
      await api('POST', '/api/auth/sign-up', { name, email, locale: i18n.locale });
      sent = true;
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>{t('sign_up')} · {brand.name}</title></svelte:head>

<h1 class="text-2xl font-semibold">{t('sign_up')}</h1>
{#if sent}
  <p class="mt-4" role="status">{t('sign_up_sent', { email })}</p>
{:else if !brand.signup}
  <p class="mt-4">{t('error_signup_closed')}</p>
{:else}
  {const domains = $derived(brand.signup.domains.map((domain) => `@${domain}`).join(', '))}
  <Providers />
  <form class="mt-6 space-y-4" onsubmit={submit}>
    <label class="block">{t('full_name')}
      <input class="field" autocomplete="name" maxlength="200" required bind:value={name} />
    </label>
    <div>
      <label class="block">{t('email')}
        <input class="field" type="email" autocomplete="username" required aria-describedby={domains && 'domains'} bind:value={email} />
      </label>
      {#if domains}<p id="domains" class="mt-1 text-sm text-stone-600">{t('sign_up_domains', { domains })}</p>{/if}
    </div>
    {#if error}<p class="text-red-700" role="alert">{error}</p>{/if}
    <button class="button w-full" disabled={busy}>{t('continue')}</button>
  </form>
{/if}
<p class="mt-4"><a class="link" href="/login">{t('back_to_sign_in')}</a></p>
