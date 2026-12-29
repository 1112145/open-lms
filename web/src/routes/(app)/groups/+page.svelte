<script lang="ts">
  import { goto } from '$app/navigation';
  import { api } from '#lib/api.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import Avatar from '#lib/Avatar.svelte';
  import CreateDialog from '#lib/CreateDialog.svelte';
  import { t } from '#lib/i18n.svelte.ts';
  import Icon from '#lib/Icon.svelte';
  import type { PageProps } from './$types';

  let { data }: PageProps = $props();

  let creating = $state(false);
  const colors = ['bg-pine-100', 'bg-amber-300', 'bg-[#9ed0c4]'];

  async function create(name: string) {
    const { id } = await api<{ id: number }>('POST', '/api/groups', { name });
    await goto(`/groups/${id}`);
  }
</script>

<svelte:head><title>{t('groups')} · {brand.name}</title></svelte:head>

<div class="flex flex-wrap items-center justify-between gap-4">
  <h1 class="page-title">{t('groups')}</h1>
  <button class="button" onclick={() => (creating = true)}><Icon name="plus" weight={2.2} />{t('new_group')}</button>
</div>

{#if creating}
  <CreateDialog title={t('new_group')} label={t('group_name')} {create} onclose={() => (creating = false)} />
{/if}

{#if data.groups.length}
  <ul class="mt-6 grid grid-cols-[repeat(auto-fill,minmax(min(18rem,100%),1fr))] gap-[22px]">
    {#each data.groups as group (group.id)}
      <li class="card relative flex flex-col p-6 hover:shadow-md">
        <h2 class="text-lg leading-snug font-bold wrap-anywhere">
          <!-- The whole card leads to the group. -->
          <a class="after:absolute after:inset-0 after:rounded-2xl" href="/groups/{group.id}">{group.name}</a>
        </h2>
        <p class="mt-1 text-sm text-stone-600">{t('members_count', { count: group.members })}</p>
        <div class="mt-auto pt-5">
          {#if group.members}
            <div class="flex pl-2.5" aria-hidden="true">
              {#each group.first_members as name, i (i)}
                <Avatar {name} look="-ml-2.5 size-[50px] border-3 border-white text-pine-900 {colors[i]}" />
              {/each}
              {#if group.members > group.first_members.length}
                <span class="-ml-2.5 flex h-[50px] min-w-[50px] items-center justify-center rounded-full border-3 border-white bg-stone-200 px-2 text-sm font-bold text-stone-700">
                  +{group.members - group.first_members.length}
                </span>
              {/if}
            </div>
          {:else}
            <a
              class="relative z-1 flex min-h-12 items-center justify-center gap-2 rounded-xl border-[1.5px] border-dashed border-stone-500 px-4 font-semibold text-brand hover:bg-stone-50"
              href="/groups/{group.id}?add"
              aria-label="{t('add_first_member')}: {group.name}"><Icon name="plus" weight={2.2} />{t('add_first_member')}</a
            >
          {/if}
        </div>
      </li>
    {/each}
  </ul>
{:else}
  <div class="card mt-6 px-6 py-14 text-center">
    <p class="text-lg font-bold">{t('no_groups')}</p>
    <p class="mt-1 text-stone-600">{t('no_groups_hint')}</p>
  </div>
{/if}
