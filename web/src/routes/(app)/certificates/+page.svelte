<script lang="ts">
  import { brand } from '#lib/brand.svelte.ts';
  import CertificateLink from '#lib/CertificateLink.svelte';
  import { formatDate, t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  const expired = (date: string) => new Date(date) < new Date();
</script>

<svelte:head><title>{t('my_certificates')} · {brand.name}</title></svelte:head>

<h1 class="text-2xl font-semibold">{t('my_certificates')}</h1>
<ul class="mt-6 divide-y divide-stone-200 rounded-lg border border-stone-300 bg-white">
  {#each data.certificates as c (c.code)}
    <li class="flex items-center gap-4 px-4 py-3">
      <div class="min-w-0 grow">
        <span class="block font-medium">{c.title}</span>
        <span class="flex flex-wrap gap-x-4 text-sm text-stone-600">
          <span>{t('issued_on', { date: formatDate(c.issued_at) })}</span>
          {#if c.expires_at}
            <span class={expired(c.expires_at) ? 'font-medium text-red-700' : ''}>
              {t(expired(c.expires_at) ? 'expired_on' : 'valid_until', { date: formatDate(c.expires_at) })}
            </span>
          {/if}
        </span>
      </div>
      <CertificateLink code={c.code} of={c.title} />
    </li>
  {:else}
    <li class="px-4 py-10 text-center text-stone-600">{t('no_certificates')}</li>
  {/each}
</ul>
