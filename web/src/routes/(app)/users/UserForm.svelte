<script lang="ts">
  import { untrack } from 'svelte';
  import { api, errorText, roles, type User } from '#lib/api.ts';
  import { i18n, t } from '#lib/i18n.svelte.ts';

  type Props = { user: User | null; onsaved: (user: User) => void; onclose: () => void };
  let { user, onsaved, onclose }: Props = $props();

  // The form keeps its own copy, and the parent creates a new form for each user.
  let form = $state(
    untrack(() => ({
      email: user?.email ?? '',
      name: user?.name ?? '',
      role: user?.role ?? 'learner',
      locale: i18n.locale,
      enabled: !user?.disabled,
    })),
  );
  let error = $state('');
  let busy = $state(false);

  function open(dialog: HTMLDialogElement) {
    dialog.showModal();
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    busy = true;
    error = '';
    const { email, name, role, locale, enabled } = form;
    try {
      onsaved(
        user
          ? await api<User>('PUT', `/api/users/${user.id}`, { name, role, disabled: !enabled })
          : await api<User>('POST', '/api/users', { email, name, role, locale }),
      );
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<dialog
  {@attach open}
  {onclose}
  aria-labelledby="form-title"
  class="m-auto w-[min(26rem,calc(100%-2rem))] rounded-lg p-6 backdrop:bg-black/40"
>
  <h2 id="form-title" class="text-xl font-semibold">{t(user ? 'edit_user' : 'add_user')}</h2>
  <form class="mt-5 space-y-4" onsubmit={submit}>
    <label class="block">{t('name')}
      <input class="field" maxlength="200" required bind:value={form.name} />
    </label>
    <label class="block">{t('email')}
      <input class="field disabled:bg-stone-100" type="email" required disabled={!!user} bind:value={form.email} />
    </label>
    <label class="block">{t('role')}
      <select class="field" bind:value={form.role}>
        {#each roles as role (role)}<option value={role}>{t(role)}</option>{/each}
      </select>
    </label>
    {#if user}
      <label class="flex items-center gap-2">
        <input type="checkbox" class="size-4 accent-teal-700" bind:checked={form.enabled} />{t('can_sign_in')}
      </label>
    {:else}
      <label class="block">{t('email_language')}
        <select class="field" bind:value={form.locale}>
          <option value="en">English</option>
          <option value="vi">Tiếng Việt</option>
        </select>
      </label>
    {/if}
    {#if error}<p class="text-red-700" role="alert">{error}</p>{/if}
    <div class="flex justify-end gap-3 pt-2">
      <button type="button" class="button-plain" onclick={onclose}>{t('cancel')}</button>
      <button class="button" disabled={busy}>{t(user ? 'save' : 'send_invitation')}</button>
    </div>
  </form>
</dialog>
