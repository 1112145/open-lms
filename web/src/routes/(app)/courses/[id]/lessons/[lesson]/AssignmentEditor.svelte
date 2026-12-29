<script lang="ts">
  import type { Assignment } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';

  let { assignment = $bindable() }: { assignment: Assignment } = $props();
  let nothing = $derived(!assignment.text && !assignment.files);
</script>

<fieldset class="space-y-2">
  <legend class="mb-2 font-semibold">{t('assignment_hand_in')}</legend>
  <label class="flex items-center gap-2">
    <input
      type="checkbox"
      form="lesson"
      class="size-4 accent-brand"
      bind:checked={assignment.text}
      {@attach (box) => box.setCustomValidity(nothing ? t('assignment_choose') : '')}
    />{t('assignment_text')}
  </label>
  <label class="flex items-center gap-2">
    <input type="checkbox" class="size-4 accent-brand" bind:checked={assignment.files} />{t('assignment_files')}
  </label>
</fieldset>
<label class="block max-w-xs">{t('pass_score')}
  <input class="field" form="lesson" type="number" min="0" max="100" required bind:value={assignment.pass_score} />
</label>
