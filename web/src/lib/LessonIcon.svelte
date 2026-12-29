<script lang="ts">
  import type { LessonKind } from './api.ts';

  /** Shows the type of a lesson. The content type is the one of its file. */
  let { kind, contentType }: { kind: LessonKind; contentType: string } = $props();

  // Drawn like the ones in Icon.svelte. They are here because learners do not need them.
  const reading = ['bg-pine-50 text-pine-600', 'M6 3.5h8.5L19 8v12.5H6zM14 3.5V8.5h5M9 13h7M9 16.5h5'];
  const elsewhere = ['bg-stone-200 text-stone-700', 'M12 3.5l7.5 4v9l-7.5 4-7.5-4v-9zM4.5 7.5l7.5 4 7.5-4M12 11.5v9'];
  const icons: Record<LessonKind, string[]> = {
    page: reading,
    file: reading,
    embed: [elsewhere[0]!, 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM3.5 12h17M12 3c5 5.5 5 12.5 0 18M12 3c-5 5.5-5 12.5 0 18'],
    quiz: ['bg-pine-900 text-white', 'M5 4h14v16H5zM8.5 9l1.2 1.2L12 8M8.5 15l1.2 1.2L12 14M14.5 9.5H16M14.5 15.5H16'],
    assignment: ['bg-pine-900 text-white', 'M4 20l1-4.5 11-11L19.5 8l-11 11zM13.5 7L17 10.5'],
    survey: [elsewhere[0]!, 'M4.5 6h15M4.5 12h10M4.5 18h6'],
    scorm: elsewhere,
    lti: elsewhere,
    cmi5: elsewhere,
  };
  const media: Record<string, string[]> = {
    video: ['bg-amber-200 text-amber-800', 'M4 5.5h16v13H4zM10.5 9.2l4.5 2.8-4.5 2.8z'],
    audio: ['bg-amber-200 text-amber-800', 'M4 10.5v3M8 7v10M12 4v16M16 8v8M20 10.5v3'],
  };
  let [look, path] = $derived(media[contentType.split('/', 1)[0]!] ?? icons[kind]);
</script>

<span class="flex size-[42px] shrink-0 items-center justify-center rounded-xl {look}">
  <svg class="size-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={path} /></svg>
</span>
