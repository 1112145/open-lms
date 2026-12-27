<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { ApiError, api, errorText } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Providers from '../Providers.svelte';

  let password = $state('');
  let error = $state('');
  let expired = $state(false);
  let busy = $state(false);
  let waiting = $state(false);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    busy = true;
    error = '';
    try {
      const body = { token: page.url.hash.slice(1), password };
      ({ waiting } = await api<{ waiting: boolean }>('POST', '/api/auth/set-password', body));
      if (!waiting) await goto('/login?saved', { replaceState: true });
    } catch (err) {
      error = errorText(err);
      expired = err instanceof ApiError && err.code === 'link_expired';
    } finally {
      busy = false;
    }
  }
</script>

{const title = $derived(t(waiting ? 'waiting_approval' : 'choose_password'))}
<svelte:head><title>{title} · {brand.name}</title></svelte:head>

<h1 class="text-2xl font-semibold">{title}</h1>
{#if waiting}
  <p class="mt-4" role="status">{t('sign_up_waiting')}</p>
{:else}
  <Providers />
  <form class="mt-6 space-y-4" onsubmit={submit}>
    <div>
      <label class="block">{t('password')}
        <input
          class="field"
          type="password"
          autocomplete="new-password"
          minlength="10"
          maxlength="100"
          required
          aria-describedby="rule"
          bind:value={password}
        />
      </label>
      <p id="rule" class="mt-1 text-sm text-stone-600">{t('password_rule')}</p>
    </div>
    {#if error}<p class="text-red-700" role="alert">{error}</p>{/if}
    <button class="button w-full" disabled={busy}>{t('save_password')}</button>
  </form>
  {#if expired}
    <p class="mt-4"><a class="link" href="/forgot-password">{t('send_link')}</a></p>
    {#if brand.signup}<p class="mt-3">{t('no_account')} <a class="link" href="/sign-up">{t('sign_up')}</a></p>{/if}
  {/if}
{/if}
