<script lang="ts">
  import { untrack } from 'svelte';
  import { Action } from '#lib/action.svelte.ts';
  import { api, roles, type User } from '#lib/api.ts';
  import Dialog from '#lib/Dialog.svelte';
  import { type Choice, findPeople } from '#lib/find.ts';
  import { formatTime, i18n, t } from '#lib/i18n.svelte.ts';
  import Picker from '#lib/Picker.svelte';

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
      manager: (user?.manager ? [{ type: 'person', detail: '', ...user.manager }] : []) as Choice[],
    })),
  );
  let password = $state<{ link: string; expires_at: string }>();
  let copied = $state(false);
  let linkField = $state<HTMLInputElement>();
  const action = new Action();
  let custom_role_id = $state(untrack(() => user?.custom_role_id ?? null));
  const custom = api<{ roles: { id: number; name: string }[] }>('GET', '/api/settings/roles');

  function submit(event: SubmitEvent) {
    event.preventDefault();
    const { email, name, role, locale, enabled } = form;
    const manager_id = form.manager[0]?.id ?? null;
    void action.run(async () =>
      onsaved(
        user
          ? await api<User>('PUT', `/api/users/${user.id}`, { name, role, disabled: !enabled, manager_id, custom_role_id })
          : await api<User>('POST', '/api/users', { email, name, role, locale, manager_id, custom_role_id }),
      ),
    );
  }

  const createLink = () =>
    action.run(async () => {
      password = await api('POST', `/api/users/${user!.id}/password-link`);
    });

  async function copy() {
    linkField!.select();
    try {
      await navigator.clipboard.writeText(password!.link);
      copied = true;
    } catch {
      // Browsers allow this only over HTTPS. The link is selected now, so Ctrl+C copies it.
    }
  }
</script>

<Dialog title={t(user ? 'edit_user' : 'add_user')} {onclose}>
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
    {#await custom then result}
      {#if result.roles.length}
        <label class="block">{t('custom_role')}
          <select class="field" bind:value={custom_role_id}>
            <option value={null}>—</option>
            {#each result.roles as option (option.id)}<option value={option.id}>{option.name}</option>{/each}
          </select>
        </label>
      {/if}
    {:catch}<p role="alert" class="text-red-700">{t('error_server_error')}</p>{/await}
    <Picker label={t('manager')} hint={t('assign_hint')} find={findPeople} limit={1} bind:chosen={form.manager} />
    {#if user}
      <label class="flex items-center gap-2">
        <input type="checkbox" class="size-4 accent-brand" bind:checked={form.enabled} />{t('can_sign_in')}
      </label>
    {:else}
      <label class="block">{t('email_language')}
        <select class="field" bind:value={form.locale}>
          <option value="en">English</option>
          <option value="vi">Tiếng Việt</option>
        </select>
      </label>
    {/if}
    {#if user && !user.disabled}
      <div class="rounded-xl bg-stone-100 p-3 text-sm">
        {#if password}
          <label class="block font-semibold">{t('password_link')}
            <input class="field font-normal" readonly bind:this={linkField} value={password.link} onfocus={(e) => e.currentTarget.select()} />
          </label>
          <p class="mt-1 text-stone-600">{t('password_link_valid', { time: formatTime(password.expires_at) })}</p>
          <button type="button" class="button-plain mt-2" onclick={copy}>{t(copied ? 'copied' : 'copy')}</button>
        {:else}
          <p>{t('password_link_hint')}</p>
          <button type="button" class="button-plain mt-2" disabled={action.busy} onclick={createLink}>{t('create_password_link')}</button>
        {/if}
      </div>
    {/if}
    {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
    <div class="flex justify-end gap-3 pt-2">
      <button type="button" class="button-plain" onclick={onclose}>{t('cancel')}</button>
      <button class="button" disabled={action.busy}>{t(user ? 'save' : 'send_invitation')}</button>
    </div>
  </form>
</Dialog>
