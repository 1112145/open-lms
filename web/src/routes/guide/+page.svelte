<script lang="ts">
  import { afterNavigate } from '$app/navigation';
  import { page } from '$app/state';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { plain } from '#lib/find.ts';
  import { i18n, t, type Locale } from '#lib/i18n.svelte.ts';
  import LanguageSwitch from '#lib/LanguageSwitch.svelte';
  import type { PageProps } from './$types';
  import Book from './Book.svelte';
  import { destination, groups, topics } from './topics.ts';

  let { data }: PageProps = $props();
  let query = $state('');
  let expanded = $state(false);
  let search: HTMLInputElement;
  const language = new Action();

  function choose(locale: Locale) {
    if (data.me) void language.run(() => api('PUT', '/api/me/locale', { locale }));
  }

  afterNavigate(() => {
    query = '';
    expanded = false;
  });

  let requested = $derived(page.url.searchParams.get('topic') ?? (data.me ? 'courses' : 'sign-in'));
  let index = $derived(topics.findIndex(topic => topic.id === requested));
  let current = $derived(topics[index]);
  let next = $derived(topics[index + 1]);
  let term = $derived(plain(query.trim()));
  // A query still works after switching the language of the results.
  let matches = $derived(term ? topics.filter(topic =>
    [topic.en, topic.vi].some(article =>
      [article.title, ...article.steps, article.tip].some(text => plain(text).includes(term))
    )) : []);
</script>

<svelte:head>
  <title>{current ? current[i18n.locale].title + ' · ' : ''}{t('guide')} · {brand.name}</title>
</svelte:head>

<header class="border-b border-stone-200 bg-white">
  <div class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 px-4 py-4">
    <a href={data.me ? '/' : '/login'} class="flex min-w-0 items-center gap-2 font-semibold">
      <img src={brand.logo ?? '/favicon.svg'} alt="" class="h-7 max-w-32 object-contain" />
      <span class="truncate">{brand.name}</span>
    </a>
    <fieldset disabled={language.busy}><LanguageSwitch onchange={choose} /></fieldset>
  </div>
  {#if language.error}<p class="mx-auto max-w-5xl px-4 pb-3 text-red-700" role="alert">{language.error}</p>{/if}
</header>

<main>
  <div class="bg-brand-soft">
    <div class="mx-auto flex max-w-5xl items-center justify-between gap-10 px-4 py-7 md:py-4">
      <div class="w-full max-w-xl">
        <h1 class="text-3xl font-semibold tracking-tight text-stone-900 sm:text-4xl">{t('guide')}</h1>
        <div class="relative mt-5">
          <svg aria-hidden="true" class="pointer-events-none absolute top-3.5 left-4 size-5 text-stone-500" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
            <circle cx="10" cy="10" r="7" /><path d="m15 15 6 6" />
          </svg>
          <input class="h-12 w-full rounded-lg border border-stone-300 bg-white pr-4 pl-12 shadow-sm placeholder:text-stone-500"
            type="search" aria-label={t('guide_search')} placeholder={t('guide_search')} bind:value={query} bind:this={search} />
        </div>
      </div>
      <Book />
    </div>
  </div>

  <div class="mx-auto max-w-5xl px-4 py-6 md:py-9">
    {#if term}
      <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-xl font-semibold" aria-live="polite">{t('guide_results')} ({matches.length})</h2>
        <button class="link text-sm" onclick={() => { query = ''; search.focus(); }}>{t('guide_reset')}</button>
      </div>
      <ul class="divide-y divide-stone-200 rounded-xl border border-stone-200 bg-white">
        {#each matches as item (item.id)}
          <li>
            <a href="?topic={item.id}" class="block p-5 hover:bg-stone-50">
              <span class="text-sm text-stone-600">{t(item.group)}</span>
              <span class="mt-1 block text-lg font-semibold text-brand-dark">{item[i18n.locale].title}</span>
              <span class="mt-1 block text-stone-700">{item[i18n.locale].steps.find(step => plain(step).includes(term)) ?? item[i18n.locale].steps[0]}</span>
            </a>
          </li>
        {:else}
          <li class="px-5 py-12 text-center">
            <p class="font-semibold">{t('no_results')}</p>
            <p class="mt-2 text-stone-600">{t('guide_no_results')}</p>
          </li>
        {/each}
      </ul>
    {:else}
      <div class="grid items-start gap-4 md:grid-cols-[15rem_minmax(0,1fr)] md:gap-8">
        <div>
          <button class="button-plain flex w-full items-center justify-between md:hidden" aria-expanded={expanded}
            aria-controls="guide-topics" onclick={() => (expanded = !expanded)}>
            {t('guide_topics')}
            <svg aria-hidden="true" class="size-4 {expanded ? 'rotate-180' : ''}" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2">
              <path d="m3 6 5 5 5-5" />
            </svg>
          </button>
          <nav id="guide-topics" aria-label={t('guide_topics')} class="mt-5 space-y-5 md:mt-0 md:block {expanded ? '' : 'hidden'}">
            {#each groups as group (group)}
              <section>
                <h2 class="mb-1.5 px-3 text-xs font-bold tracking-wider text-stone-600 uppercase">{t(group)}</h2>
                {#each topics.filter(topic => topic.group === group) as item (item.id)}
                  <a href="?topic={item.id}" aria-current={current === item ? 'page' : undefined}
                    class="block rounded-md px-3 py-2 text-[0.94rem] {current === item ? 'bg-brand-soft font-semibold text-brand-dark' : 'text-stone-700 hover:bg-stone-200'}">
                    {item[i18n.locale].title}
                  </a>
                {/each}
              </section>
            {/each}
          </nav>
        </div>

        {#if current}
          {const article = $derived(current[i18n.locale])}
          {const href = $derived(destination(current.link, data.me))}
          <article aria-labelledby="topic" class="rounded-xl border border-stone-200 bg-white px-5 py-6 shadow-sm sm:p-9">
            <p class="text-sm font-semibold text-brand-dark">{t(current.group)}</p>
            <h2 id="topic" class="mt-1 text-2xl leading-tight font-semibold tracking-tight sm:text-3xl">{article.title}</h2>
            <ol class="mt-7 space-y-5">
              {#each article.steps as step, i (i)}
                <li class="flex items-start gap-3.5 leading-7 text-stone-800">
                  <span class="grid size-7 shrink-0 place-items-center rounded-full bg-brand-soft text-sm font-semibold text-brand-dark" aria-hidden="true">{i + 1}</span>
                  <span>{step}</span>
                </li>
              {/each}
            </ol>
            <aside class="mt-7 flex items-start gap-3 rounded-lg bg-amber-50 p-4 text-sm leading-6 text-stone-800">
              <svg class="mt-0.5 size-5 shrink-0 text-amber-700" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                <path d="M9 18h6c0-4 4-4 4-9a7 7 0 0 0-14 0c0 5 4 5 4 9ZM10 21h4" />
              </svg>
              <div><h3 class="font-semibold">{t('guide_tip')}</h3><p>{article.tip}</p></div>
            </aside>
            {#if href}
              <a href={href} class="button mt-6 gap-3">{t(current.link)} <span aria-hidden="true">→</span></a>
            {/if}
            {#if next}
              <a class="mt-7 flex items-center justify-end gap-3 border-t border-stone-200 pt-5 text-right text-brand-dark hover:underline" href="?topic={next.id}">
                <span><span class="block text-xs text-stone-600">{t('guide_next')}</span><span class="font-medium">{next[i18n.locale].title}</span></span>
                <span aria-hidden="true">→</span>
              </a>
            {/if}
          </article>
        {:else}
          <div class="rounded-xl border border-stone-200 bg-white p-6">
            <p>{t('guide_missing')}</p>
            <a href="/guide" class="link mt-4 inline-block">{t('guide')}</a>
          </div>
        {/if}
      </div>
    {/if}
  </div>
</main>
