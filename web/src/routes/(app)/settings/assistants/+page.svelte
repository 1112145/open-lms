<script lang="ts" module>
  const texts = {
    en: {
      intro: 'People can connect their own AI assistant, which then works with their account. It sees only what they may see, and each person decides for themselves. It cannot complete lessons, take quizzes, grade, publish or manage users.',
      allowed: 'Assistants that people can connect',
      claude: 'On the web, in the desktop and phone apps',
      chatgpt: 'On the web and in the apps',
      gemini: 'The Gemini app and Antigravity by Google',
      computer: 'Such as Claude Code or Gemini CLI. This site cannot tell these apps apart, so allow them only if people here need them.',
      write: 'Let assistants make changes',
      write_hint: 'For people who can edit courses. They can let an assistant assign courses and write drafts. A person has to review every draft before it can be published. Without this, assistants only read.',
      privacy: 'What an assistant reads is sent to the company behind it, under the terms of each person’s account there. Check that this fits the rules of your organization, because lessons and the names, email addresses and progress of learners can be part of it.',
      address: 'Address of this site for assistants',
      address_hint: 'It has to be reachable from the internet over HTTPS.',
      guide: 'Steps for each assistant',
      apps: 'Other apps',
      apps_hint: 'For assistants that need a client ID and a secret, such as Gemini Enterprise, and for any app that is not in the list above.',
      app_name: 'Name of the app',
      redirect: 'Redirect URI',
      redirect_hint: 'The app shows it, or its documentation does. For Gemini Enterprise it is https://vertexaisearch.cloud.google.com/oauth-redirect',
      add: 'Add app',
      once: 'Enter these values in the app. The secret is shown only this time.',
      client: 'Client ID',
      secret: 'Client secret',
      authorization: 'Authorization URL',
      token: 'Token URL',
      scopes: 'Scopes',
      confirm: 'Remove {name}? Everyone who has connected it loses the connection.',
    },
    vi: {
      intro: 'Mỗi người có thể kết nối trợ lý AI của riêng mình, và trợ lý làm việc bằng tài khoản của họ. Trợ lý chỉ thấy những gì người đó được xem, và mỗi người tự quyết định. Trợ lý không thể hoàn thành bài, làm bài kiểm tra, chấm điểm, xuất bản hay quản lý người dùng.',
      allowed: 'Các trợ lý được phép kết nối',
      claude: 'Trên web, ứng dụng máy tính và điện thoại',
      chatgpt: 'Trên web và trong ứng dụng',
      gemini: 'Ứng dụng Gemini và Antigravity của Google',
      computer: 'Như Claude Code hoặc Gemini CLI. Trang này không phân biệt được các ứng dụng đó, nên chỉ bật khi đơn vị thật sự cần.',
      write: 'Cho phép trợ lý thay đổi',
      write_hint: 'Dành cho người được sửa khóa học. Họ có thể cho trợ lý giao khóa học và soạn bản nháp. Mọi bản nháp phải có người duyệt trước khi xuất bản. Nếu tắt, trợ lý chỉ được xem.',
      privacy: 'Nội dung trợ lý đọc được sẽ gửi tới công ty cung cấp trợ lý, theo điều khoản tài khoản của từng người ở đó. Hãy kiểm tra xem điều này có hợp quy định của đơn vị không, vì trong đó có thể có bài học, tên, email và tiến độ của học viên.',
      address: 'Địa chỉ của trang này dành cho trợ lý',
      address_hint: 'Địa chỉ phải truy cập được từ internet qua HTTPS.',
      guide: 'Các bước cho từng trợ lý',
      apps: 'Ứng dụng khác',
      apps_hint: 'Dành cho trợ lý cần client ID và mã bí mật, như Gemini Enterprise, và cho ứng dụng không có trong danh sách trên.',
      app_name: 'Tên ứng dụng',
      redirect: 'Redirect URI',
      redirect_hint: 'Xem trong ứng dụng hoặc tài liệu của ứng dụng. Với Gemini Enterprise là https://vertexaisearch.cloud.google.com/oauth-redirect',
      add: 'Thêm ứng dụng',
      once: 'Nhập các giá trị này vào ứng dụng. Mã bí mật chỉ hiện một lần này.',
      client: 'Client ID',
      secret: 'Client secret',
      authorization: 'Authorization URL',
      token: 'Token URL',
      scopes: 'Scopes',
      confirm: 'Gỡ {name}? Mọi người đã kết nối ứng dụng này sẽ mất kết nối.',
    },
  };
</script>

<script lang="ts">
  import { untrack } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api } from '#lib/api.ts';
  import { assistantName, assistants } from '#lib/assistants.ts';
  import { brand, loadBrand } from '#lib/brand.svelte.ts';
  import CopyField from '#lib/CopyField.svelte';
  import { fill, formatDate, i18n, t } from '#lib/i18n.svelte.ts';
  import type { PageProps } from './$types';
  import type { App, Settings } from './+page.ts';

  let { data }: PageProps = $props();

  const url = '/api/settings/assistants';
  let m = $derived(texts[i18n.locale]);
  let settings = $state(untrack(() => data.settings));
  let form = $state(untrack(() => ({ assistants: data.settings.assistants, write: data.settings.write })));
  let saved = $state(false);
  let app = $state({ name: '', redirect_uri: '' });
  let made = $state<{ client_id: string; secret: string }>();
  const action = new Action();
  const appAction = new Action();

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    saved = await action.run(async () => {
      settings = await api<Settings>('PUT', url, form);
      form = { assistants: settings.assistants, write: settings.write };
      // The account menu shows or hides the link.
      await loadBrand();
    });
  }

  async function reload() {
    settings = await api<Settings>('GET', url);
    await loadBrand();
  }

  function add(event: SubmitEvent) {
    event.preventDefault();
    void appAction.run(async () => {
      made = await api('POST', `${url}/apps`, app);
      app = { name: '', redirect_uri: '' };
      await reload();
    });
  }

  function remove(item: App) {
    if (!confirm(fill(m.confirm, { name: item.name }))) return;
    void appAction.run(async () => {
      await api('DELETE', `${url}/apps/${item.id}`);
      made = undefined;
      await reload();
    });
  }
</script>

<svelte:head><title>{t('ai_assistants')} · {brand.name}</title></svelte:head>

<form class="panel mt-6 max-w-3xl space-y-6" onsubmit={submit} oninput={() => (saved = false)}>
  <p>{m.intro}</p>
  <fieldset>
    <legend class="font-semibold">{m.allowed}</legend>
    {#each assistants as id (id)}
      <div class="mt-3">
        <label class="flex items-baseline gap-2 font-semibold">
          <input type="checkbox" value={id} aria-describedby="{id}-hint" bind:group={form.assistants} />{assistantName(id)}
        </label>
        <p id="{id}-hint" class="pl-5 text-sm text-stone-600">{m[id]}</p>
      </div>
    {/each}
  </fieldset>
  <div>
    <label class="flex items-baseline gap-2 font-semibold">
      <input type="checkbox" aria-describedby="write-hint" bind:checked={form.write} />{m.write}
    </label>
    <p id="write-hint" class="mt-1 pl-5 text-sm text-stone-600">{m.write_hint}</p>
  </div>
  <p class="rounded-xl bg-amber-50 p-4 text-stone-800">{m.privacy}</p>
  {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
  <div class="flex items-center gap-4">
    <button class="button" disabled={action.busy}>{t('save')}</button>
    {#if saved}<span class="text-brand-dark" role="status">{t('saved')}</span>{/if}
  </div>
</form>

{#if brand.assistants}
  <section class="panel mt-6 max-w-3xl">
    <CopyField label={m.address} value="{settings.address}/mcp" />
    <p class="mt-1 text-sm text-stone-600">{m.address_hint}</p>
    <p class="mt-3"><a class="link" href="/guide/ai">{m.guide} →</a></p>
  </section>
{/if}

<section class="panel mt-6 max-w-3xl space-y-5">
  <div>
    <h2 class="text-lg font-bold">{m.apps}</h2>
    <p class="mt-1 text-stone-700">{m.apps_hint}</p>
  </div>
  <form class="space-y-4" onsubmit={add}>
    <label class="block">{m.app_name}<input class="field" required maxlength="200" autocomplete="off" bind:value={app.name} /></label>
    <div>
      <label class="block">{m.redirect}
        <input class="field" required maxlength="500" autocomplete="off" autocapitalize="none" spellcheck="false" aria-describedby="redirect-hint" bind:value={app.redirect_uri} />
      </label>
      <p id="redirect-hint" class="mt-1 text-sm wrap-anywhere text-stone-600">{m.redirect_hint}</p>
    </div>
    <button class="button" disabled={appAction.busy}>{m.add}</button>
  </form>
  {#if made}
    <div class="space-y-3 rounded-xl bg-brand-soft p-4" role="status">
      <p class="font-semibold">{m.once}</p>
      <CopyField label={m.client} value={made.client_id} />
      <CopyField label={m.secret} value={made.secret} />
      <CopyField label={m.authorization} value="{settings.address}/oauth/authorize" />
      <CopyField label={m.token} value="{settings.address}/oauth/token" />
      <CopyField label={m.scopes} value={settings.write ? 'lms.read lms.write' : 'lms.read'} />
      <button class="link min-h-10" onclick={() => (made = undefined)}>{t('close')}</button>
    </div>
  {/if}
  {#if appAction.error}<p class="text-red-700" role="alert">{appAction.error}</p>{/if}
  {#if settings.apps.length}
    <ul class="divide-y divide-stone-200">
      {#each settings.apps as item (item.id)}
        <li class="flex flex-wrap items-center justify-between gap-3 py-4">
          <div class="min-w-0">
            <p class="font-semibold wrap-anywhere">{item.name}</p>
            <p class="text-sm wrap-anywhere text-stone-700">{item.client_id} · {item.redirect_uri} · {formatDate(item.created_at)}</p>
          </div>
          <button class="button-plain" aria-label="{t('delete')}: {item.name}" disabled={appAction.busy} onclick={() => remove(item)}>{t('delete')}</button>
        </li>
      {/each}
    </ul>
  {/if}
</section>
