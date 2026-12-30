<script lang="ts">
  import { page } from '$app/state';
  import { assistantName, assistants } from '#lib/assistants.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import CopyField from '#lib/CopyField.svelte';
  import { fill, i18n, t } from '#lib/i18n.svelte.ts';
  import Tabs from '#lib/Tabs.svelte';
  import Top from '../Top.svelte';
  import type { PageProps } from './$types';
  import { clients, texts } from './clients.ts';

  let { data }: PageProps = $props();

  let m = $derived(texts[i18n.locale]);
  let url = $derived(brand.assistants?.url ?? `${location.origin}/mcp`);
  let on = $derived(brand.assistants?.names ?? []);
  let chosen = $derived(assistants.find((id) => id === page.url.searchParams.get('for')) ?? assistants.find((id) => on.includes(id)) ?? 'claude');
  let client = $derived(clients(brand.name, url)[chosen][i18n.locale]);
  let questions = $derived([
    ...m.learner,
    ...(data.me?.has_team ? m.team : []),
    ...(data.me?.permissions.includes('courses.edit') ? m.editor : []),
  ]);
  const say = (text: string) => fill(text, { site: brand.name });
</script>

<svelte:head><title>{m.title} · {brand.name}</title></svelte:head>

<Top me={data.me} />
<main class="mx-auto max-w-3xl px-4 py-7 md:py-9">
  <p><a class="link" href="/guide">← {t('guide')}</a></p>
  <h1 class="page-title mt-3">{m.title}</h1>
  <p class="mt-3 text-lg text-stone-700">{m.intro}</p>
  {#if brand.assistants}
    <div class="card mt-6 px-5 py-4"><CopyField label={m.address} value={url} /></div>
  {:else}
    <p class="mt-6 rounded-xl bg-amber-50 p-4 text-stone-800" role="status">{m.off}</p>
  {/if}

  <h2 class="mt-9 mb-3 text-xl font-bold">{m.choose}</h2>
  <Tabs label={m.choose} tabs={assistants.map((id) => ({ href: `?for=${id}`, label: assistantName(id), current: id === chosen }))} />
  <section class="card mt-4 px-5 py-6 md:px-7" aria-label={assistantName(chosen)}>
    {#if brand.assistants && !on.includes(chosen)}
      <p class="mb-5 rounded-xl bg-amber-50 p-4 text-stone-800" role="status">{m.none}</p>
    {/if}
    <ol class="space-y-5">
      {#each client.steps as step, i (step.text)}
        <li class="flex items-start gap-3.5 leading-7">
          <span class="grid size-7 shrink-0 place-items-center rounded-full bg-brand-soft text-sm font-semibold text-brand-dark" aria-hidden="true">{i + 1}</span>
          <div class="min-w-0 grow">
            <p>{say(step.text)}</p>
            {#if step.link}<a class="button-plain mt-3" href={step.link.href} target="_blank" rel="noopener">{step.link.label} <span aria-hidden="true">↗</span></a>{/if}
            {#if step.copy}<div class="mt-2"><CopyField label={m.command} value={step.copy} /></div>{/if}
          </div>
        </li>
      {/each}
    </ol>
    <h3 class="mt-7 font-semibold">{m.good_to_know}</h3>
    <ul class="mt-2 list-disc space-y-1.5 pl-5 text-stone-700">
      {#each client.notes as note (note)}<li>{say(note)}</li>{/each}
      {#if chosen !== 'computer'}<li>{m.labels}</li>{/if}
    </ul>
  </section>

  <h2 class="mt-9 text-xl font-bold">{m.ask}</h2>
  <ul class="mt-3 space-y-2">
    {#each questions as question (question)}<li class="card px-5 py-3">“{question}”</li>{/each}
  </ul>
  <p class="mt-4 text-stone-700">{m.limits}</p>

  <h2 class="mt-9 text-xl font-bold">{m.trouble}</h2>
  <dl class="card mt-3 divide-y divide-stone-200">
    {#each m.problems as { q, a } (q)}
      <div class="px-5 py-4"><dt class="font-semibold">{q}</dt><dd class="mt-1 text-stone-700">{a}</dd></div>
    {/each}
  </dl>
  {#if data.me && brand.assistants}<p class="mt-7"><a class="link" href="/assistants">{m.manage} →</a></p>{/if}
</main>
