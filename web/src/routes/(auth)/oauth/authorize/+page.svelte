<script lang="ts" module>
  const texts = {
    en: {
      title: 'Connect {app} to {site}',
      title_unknown: 'Connect an AI assistant',
      sign_in: 'Sign in to {site} first. Then you see what the assistant asks for.',
      account: 'Your account',
      other_account: 'Use another account',
      can: '{app} will be able to',
      learn: 'see your courses, progress, due dates and certificates, and read your lessons',
      team: 'see the progress of the people in your team',
      edit: 'see the courses that you can edit, with their lessons and learners, and find people and groups',
      reports: 'see the reports of the whole organization',
      write: 'Let it make changes too',
      write_hint: 'It can assign courses, and write drafts of courses, lessons and questions. Learners see a draft only after a person has reviewed and published it.',
      never: 'It cannot complete lessons, take quizzes or hand in work for you.',
      provider: 'What {app} reads is sent to the company behind it, under the terms of your account there.',
      computer: 'This request comes from an app on this computer. We cannot tell which one it is.',
      warning: 'Allow this only if you have just started connecting {app} yourself. The permission goes to {host}.',
      undo: 'You can disconnect it at any time under “AI assistants”.',
      allow: 'Allow',
      deny: 'Do not allow',
      leaving: 'Going back to {app}…',
      leaving_hint: 'If nothing happens, close this page and look at the page or app where you started.',
      nothing: 'Start connecting in the assistant, such as Claude, ChatGPT or Gemini. It then opens this page.',
      assistants_off: 'AI assistants are turned off here. An administrator can turn them on under Settings, “AI assistants”.',
      assistant_off: 'This assistant is turned off here. An administrator can turn it on under Settings, “AI assistants”.',
      app_unknown: 'We do not know the app that opened this page, so it gets no access. An administrator can add it under Settings, “AI assistants”.',
      help: 'How to connect an assistant',
    },
    vi: {
      title: 'Kết nối {app} với {site}',
      title_unknown: 'Kết nối trợ lý AI',
      sign_in: 'Hãy đăng nhập {site} trước. Sau đó bạn sẽ thấy trợ lý xin những quyền gì.',
      account: 'Tài khoản của bạn',
      other_account: 'Dùng tài khoản khác',
      can: '{app} sẽ được phép',
      learn: 'xem khóa học, tiến độ, hạn học và chứng chỉ của bạn, và đọc các bài học của bạn',
      team: 'xem tiến độ của những người trong đội của bạn',
      edit: 'xem các khóa học bạn được sửa, gồm bài học và học viên, và tìm người dùng, nhóm',
      reports: 'xem báo cáo của cả tổ chức',
      write: 'Cho phép cả thay đổi',
      write_hint: 'Trợ lý được giao khóa học và soạn bản nháp khóa học, bài học, câu hỏi. Học viên chỉ thấy bản nháp sau khi có người duyệt và xuất bản.',
      never: 'Trợ lý không thể hoàn thành bài, làm bài kiểm tra hay nộp bài thay bạn.',
      provider: 'Nội dung {app} đọc được sẽ gửi tới công ty cung cấp trợ lý, theo điều khoản tài khoản của bạn ở đó.',
      computer: 'Yêu cầu này đến từ một ứng dụng trên máy tính này. Chúng tôi không xác định được đó là ứng dụng nào.',
      warning: 'Chỉ cho phép nếu chính bạn vừa bắt đầu kết nối {app}. Quyền truy cập sẽ được gửi tới {host}.',
      undo: 'Bạn có thể ngắt kết nối bất cứ lúc nào trong mục “Trợ lý AI”.',
      allow: 'Cho phép',
      deny: 'Không cho phép',
      leaving: 'Đang quay lại {app}…',
      leaving_hint: 'Nếu không có gì xảy ra, hãy đóng trang này và xem lại trang hoặc ứng dụng nơi bạn bắt đầu.',
      nothing: 'Hãy bắt đầu kết nối từ trợ lý, như Claude, ChatGPT hoặc Gemini. Trợ lý sẽ tự mở trang này.',
      assistants_off: 'Trang này đang tắt trợ lý AI. Quản trị viên có thể bật trong Cài đặt, mục “Trợ lý AI”.',
      assistant_off: 'Trợ lý này đang bị tắt. Quản trị viên có thể bật trong Cài đặt, mục “Trợ lý AI”.',
      app_unknown: 'Chúng tôi không biết ứng dụng đã mở trang này, nên không cấp quyền. Quản trị viên có thể thêm ứng dụng trong Cài đặt, mục “Trợ lý AI”.',
      help: 'Cách kết nối trợ lý AI',
    },
  };
</script>

<script lang="ts">
  import { onMount } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { ApiError, api, type Me } from '#lib/api.ts';
  import { assistantName } from '#lib/assistants.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { fill, i18n } from '#lib/i18n.svelte.ts';
  import SignIn from '../../SignIn.svelte';

  type Ask = { assistant: string; host: string; write: boolean; redirect: string; name: string; email: string };

  // Google and Microsoft lead back here without the request, so this tab remembers it.
  const memory = 'connect';
  let query = '';
  let me = $state<Me>();
  let ask = $state<Ask>();
  let write = $state(false);
  /** What the page shows instead of the question. */
  let stage = $state<'loading' | 'sign_in' | 'ask' | 'leaving' | 'nothing' | 'assistants_off' | 'assistant_off' | 'app_unknown'>('loading');
  const action = new Action();

  let m = $derived(texts[i18n.locale]);
  let app = $derived(ask ? assistantName(ask.assistant, true) : '');
  let title = $derived(app ? say(m.title) : m.title_unknown);
  let abilities = $derived([
    m.learn,
    ...(me?.has_team ? [m.team] : []),
    ...(me?.permissions.includes('courses.edit') ? [m.edit] : []),
    ...(me?.permissions.includes('reports.view') ? [m.reports] : []),
  ]);

  function say(text: string): string {
    const said = fill(text, { app, site: brand.name, host: ask?.host ?? '' });
    return said.charAt(0).toUpperCase() + said.slice(1);
  }

  onMount(() => {
    const given = new URLSearchParams(location.search);
    if (given.size && !given.has('error')) {
      query = location.search.slice(1);
      sessionStorage.setItem(memory, query);
    } else {
      query = sessionStorage.getItem(memory) ?? '';
    }
    if (query) void action.run(load);
    else stage = 'nothing';
  });

  async function load() {
    try {
      ask = await api<Ask>('GET', `/api/oauth/authorize?${query}`);
      if (ask.redirect) return leave(ask.redirect);
      me = await api<Me>('GET', '/api/me');
      write = ask.write;
      stage = 'ask';
    } catch (err) {
      const code = err instanceof ApiError ? err.code : '';
      if (code === 'not_signed_in') stage = 'sign_in';
      else if (code === 'assistants_off' || code === 'assistant_off' || code === 'app_unknown') stage = code;
      else throw err;
    }
  }

  function leave(redirect: string) {
    sessionStorage.removeItem(memory);
    stage = 'leaving';
    location.href = redirect;
  }

  const decide = (allow: boolean) =>
    action.run(async () => {
      leave((await api<{ redirect: string }>('POST', '/api/oauth/authorize', { query, allow, write })).redirect);
    });

  const signOut = () =>
    action.run(async () => {
      await api('POST', '/api/auth/logout');
      ask = undefined;
      stage = 'sign_in';
    });
</script>

<svelte:head><title>{title} · {brand.name}</title></svelte:head>

<h1 class="page-title">{title}</h1>
{#if stage === 'sign_in'}
  <p class="mt-3">{say(m.sign_in)}</p>
  <SignIn then="connect" done={load} />
{:else if stage === 'ask' && ask}
  <div class="mt-5 flex flex-wrap items-center justify-between gap-x-4 rounded-xl bg-white px-4 py-3">
    <p class="min-w-0 wrap-anywhere">
      <span class="block text-sm text-stone-600">{m.account}</span>
      <span class="font-semibold">{ask.name}</span> <span class="text-sm text-stone-700">{ask.email}</span>
    </p>
    <button class="link min-h-10 text-sm" disabled={action.busy} onclick={signOut}>{m.other_account}</button>
  </div>
  <h2 class="mt-6 font-semibold">{say(m.can)}</h2>
  <ul class="mt-2 list-disc space-y-1 pl-5">
    {#each abilities as text (text)}<li>{text}</li>{/each}
  </ul>
  {#if ask.write}
    <label class="mt-4 flex items-baseline gap-2 font-semibold">
      <input type="checkbox" aria-describedby="write-hint" bind:checked={write} />{m.write}
    </label>
    <p id="write-hint" class="mt-1 text-sm text-stone-700">{m.write_hint}</p>
  {/if}
  <p class="mt-4 text-sm text-stone-700">{m.never} {say(m.provider)}</p>
  <div class="mt-4 space-y-2 rounded-xl bg-amber-50 p-4 text-sm text-stone-800">
    {#if ask.assistant === 'computer'}<p class="font-semibold">{m.computer}</p>{/if}
    <p class="wrap-anywhere">{say(m.warning)}</p>
  </div>
  <div class="mt-6 flex flex-wrap gap-3">
    <button class="button grow" disabled={action.busy} onclick={() => decide(true)}>{m.allow}</button>
    <button class="button-plain grow" disabled={action.busy} onclick={() => decide(false)}>{m.deny}</button>
  </div>
  <p class="mt-4 text-sm text-stone-700">{m.undo}</p>
{:else if stage === 'leaving'}
  <p class="mt-4" role="status">{say(m.leaving)}</p>
  <p class="mt-2 text-sm text-stone-700">{m.leaving_hint}</p>
{:else if stage !== 'loading' && stage !== 'ask'}
  <p class="mt-4">{m[stage]}</p>
  <p class="mt-4"><a class="link" href="/guide/ai">{m.help}</a></p>
{/if}
{#if action.error}<p class="mt-4 text-red-700" role="alert">{action.error}</p>{/if}
