<script lang="ts">
  import { api, errorText } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';

  let email = $state('');
  let error = $state('');
  let busy = $state(false);
  let sent = $state(false);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    busy = true;
    error = '';
    try {
      await api('POST', '/api/auth/forgot-password', { email });
      sent = true;
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>{t('forgot_password')} · {brand.name}</title></svelte:head>

<h1 class="text-2xl font-semibold">{t('forgot_password')}</h1>
{#if sent}
  <p class="mt-4" role="status">{t('link_sent')}</p>
{:else}
  <p class="mt-4 text-stone-700">{t('forgot_intro')}</p>
  <form class="mt-6 space-y-4" onsubmit={submit}>
    <label class="block">{t('email')}
      <input class="field" type="email" autocomplete="username" required bind:value={email} />
    </label>
    {#if error}<p class="text-red-700" role="alert">{error}</p>{/if}
    <button class="button w-full" disabled={busy}>{t('send_link')}</button>
  </form>
{/if}
<p class="mt-4"><a class="link" href="/login">{t('back_to_sign_in')}</a></p>
