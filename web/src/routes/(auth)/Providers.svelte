<script lang="ts">
  import { brand } from '#lib/brand.svelte.ts';
  import { i18n, t } from '#lib/i18n.svelte.ts';

  let { then }: { then?: 'connect' } = $props();
</script>

{#if brand.sso?.length}
  <div class="mt-6 space-y-3">
    <!-- Google and Microsoft let people choose an account. Other providers may go on with the one they know. -->
    {#each brand.sso.flatMap((id) => (id === 'enterprise' ? [id, 'other'] : id)) as id (id)}
      <a class="button-plain flex gap-3" href="/api/auth/sso/{id === 'other' ? 'enterprise' : id}?locale={i18n.locale}{then ? `&then=${then}` : ''}{id === 'other' ? '&prompt=login' : ''}" data-sveltekit-reload>
        {#if id === 'google'}
          <svg class="size-5" viewBox="0 0 48 48" aria-hidden="true">
            <path fill="#ea4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z" />
            <path fill="#4285f4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z" />
            <path fill="#fbbc05" d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z" />
            <path fill="#34a853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z" />
          </svg>
        {:else if id === 'microsoft'}
          <svg class="size-5" viewBox="0 0 21 21" aria-hidden="true">
            <path fill="#f25022" d="M1 1h9v9H1z" /><path fill="#7fba00" d="M11 1h9v9h-9z" />
            <path fill="#00a4ef" d="M1 11h9v9H1z" /><path fill="#ffb900" d="M11 11h9v9h-9z" />
          </svg>
        {/if}
        {t(id === 'other' ? 'use_other' : 'continue_with', { provider: id === 'google' ? 'Google' : id === 'microsoft' ? 'Microsoft' : t('enterprise') })}
      </a>
    {/each}
  </div>
  <p class="my-6 flex items-center gap-3 text-sm text-stone-600 before:h-px before:flex-1 before:bg-stone-300 after:h-px after:flex-1 after:bg-stone-300">
    {t('or')}
  </p>
{/if}
