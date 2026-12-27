<script lang="ts">
  import { Action } from './action.svelte.ts';
  import Dialog from './Dialog.svelte';
  import { t } from './i18n.svelte.ts';

  type Props = {
    title: string;
    /** The label of the name. */
    label: string;
    create: (name: string) => Promise<void>;
    onclose: () => void;
  };
  let { title, label, create, onclose }: Props = $props();

  let name = $state('');
  const action = new Action();

  function submit(event: SubmitEvent) {
    event.preventDefault();
    void action.run(() => create(name));
  }
</script>

<Dialog {title} {onclose}>
  <form class="mt-5 space-y-4" onsubmit={submit}>
    <label class="block">{label}<input class="field" maxlength="200" required bind:value={name} /></label>
    {#if action.error}<p class="text-red-700" role="alert">{action.error}</p>{/if}
    <div class="flex justify-end gap-3">
      <button type="button" class="button-plain" onclick={onclose}>{t('cancel')}</button>
      <button class="button" disabled={action.busy}>{t('create')}</button>
    </div>
  </form>
</Dialog>
