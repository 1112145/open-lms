<script lang="ts">
  let { value, max, label }: { value: number; max: number; label: string } = $props();
</script>

<div>
  <div
    role="progressbar"
    aria-label={label}
    aria-valuemin="0"
    aria-valuemax={max}
    aria-valuenow={value}
    class="h-2.5 overflow-hidden rounded-full bg-stone-200"
  >
    <div class="h-full rounded-full bg-brand" style:width="{max ? Math.min(100, (100 * value) / max) : 0}%"></div>
  </div>
  <p class="mt-1.5 text-sm text-stone-600">{label}</p>
</div>
