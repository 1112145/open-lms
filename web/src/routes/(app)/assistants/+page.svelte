<script lang="ts" module>
  const texts = {
    en: {
      intro: 'Ask Claude, ChatGPT or Gemini about your courses. The assistant uses your account and sees only what you may see here.',
      off: 'Your organization has not turned on AI assistants.',
      address: 'Address of this site for assistants',
      address_hint: 'Add this address in your assistant. Then this site opens, and you decide what the assistant may do.',
      how: 'How to connect {name}',
      connected: 'Your connections',
      none: 'You have not connected an assistant yet.',
      may_write: 'May read and make changes',
      may_read: 'May only read',
      used: 'Last used {time}',
      disconnect: 'Disconnect',
      confirm: 'Disconnect {name}? It loses access right away.',
      password: 'Everything here is also disconnected when you change your password.',
    },
    vi: {
      intro: 'Hỏi Claude, ChatGPT hoặc Gemini về khóa học của bạn. Trợ lý dùng tài khoản của bạn và chỉ thấy những gì bạn được xem ở đây.',
      off: 'Đơn vị của bạn chưa bật trợ lý AI.',
      address: 'Địa chỉ của trang này dành cho trợ lý',
      address_hint: 'Thêm địa chỉ này vào trợ lý bạn dùng. Sau đó trang này sẽ mở ra để bạn chọn trợ lý được làm gì.',
      how: 'Cách kết nối {name}',
      connected: 'Các kết nối của bạn',
      none: 'Bạn chưa kết nối trợ lý nào.',
      may_write: 'Được xem và thay đổi',
      may_read: 'Chỉ được xem',
      used: 'Dùng lần cuối {time}',
      disconnect: 'Ngắt kết nối',
      confirm: 'Ngắt kết nối {name}? Trợ lý sẽ mất quyền truy cập ngay.',
      password: 'Khi bạn đổi mật khẩu, mọi kết nối ở đây cũng bị ngắt.',
    },
  };
</script>

<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { assistantName, assistants } from '#lib/assistants.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import CopyField from '#lib/CopyField.svelte';
  import { fill, formatTime, i18n, t } from '#lib/i18n.svelte.ts';

  type Connection = { id: number; assistant: string; write: boolean; created_at: string; used_at: string };

  let m = $derived(texts[i18n.locale]);
  let connections = $state<Connection[]>();
  const action = new Action();

  const load = async () => {
    connections = (await api<{ connections: Connection[] }>('GET', '/api/my/assistants')).connections;
  };
  onMount(() => void action.run(load));

  function disconnect(c: Connection) {
    if (!confirm(fill(m.confirm, { name: assistantName(c.assistant, true) }))) return;
    void action.run(async () => {
      await api('DELETE', `/api/my/assistants/${c.id}`);
      await load();
    });
  }
</script>

<svelte:head><title>{t('ai_assistants')} · {brand.name}</title></svelte:head>

<h1 class="page-title">{t('ai_assistants')}</h1>
<p class="mt-3 max-w-3xl text-stone-700">{m.intro}</p>
{#if brand.assistants}
  <section class="panel mt-6 max-w-3xl">
    <CopyField label={m.address} value={brand.assistants.url} />
    <p class="mt-2 text-stone-700">{m.address_hint}</p>
    <ul class="mt-4 flex flex-wrap gap-3">
      {#each assistants.filter((id) => brand.assistants?.names.includes(id)) as id (id)}
        <li><a class="button-plain" href="/guide/ai?for={id}">{fill(m.how, { name: assistantName(id, true) })}</a></li>
      {/each}
    </ul>
  </section>
{:else}
  <p class="panel mt-6 max-w-3xl">{m.off}</p>
{/if}
{#if connections}
  <section class="mt-8 max-w-3xl">
    <h2 class="text-xl font-bold">{m.connected}</h2>
    {#if connections.length}
      <ul class="card mt-3 divide-y divide-stone-200">
        {#each connections as c (c.id)}
          <li class="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
            <div class="min-w-0">
              <p class="font-semibold wrap-anywhere">{assistantName(c.assistant)}</p>
              <p class="text-sm text-stone-700">{c.write ? m.may_write : m.may_read} · {fill(m.used, { time: formatTime(c.used_at) })}</p>
            </div>
            <button class="button-plain" aria-label="{m.disconnect}: {assistantName(c.assistant)}" disabled={action.busy} onclick={() => disconnect(c)}>{m.disconnect}</button>
          </li>
        {/each}
      </ul>
      <p class="mt-3 text-sm text-stone-700">{m.password}</p>
    {:else}
      <p class="mt-2 text-stone-700">{m.none}</p>
    {/if}
  </section>
{/if}
{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
