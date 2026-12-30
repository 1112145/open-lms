<script lang="ts">
  import { page } from '$app/state';
  import { ApiError, api, errorText } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';
  import Providers from './Providers.svelte';

  type Props = {
    /** Runs when the person has signed in. */
    done: () => Promise<void>;
    /** Where Google and Microsoft lead back to, if it is not the first page. */
    then?: 'connect';
  };
  let { done, then }: Props = $props();

  let email = $state('');
  let password = $state('');
  // Signing in at Google or Microsoft ends here if it did not work.
  const problem = page.url.searchParams.get('error');
  let error = $state(problem ? errorText(new ApiError(403, problem)) : '');
  let busy = $state(false);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    busy = true;
    error = '';
    try {
      await api('POST', '/api/auth/login', { email, password });
      await done();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<Providers {then} />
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
