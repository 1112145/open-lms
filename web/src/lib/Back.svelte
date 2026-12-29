<script lang="ts">
  import Icon from './Icon.svelte';

  let { href, label }: { href: string; label: string } = $props();
</script>

<p class="mb-3.5"><a class="link inline-flex min-h-8 items-center gap-2" {href}><Icon name="back" />{label}</a></p>
