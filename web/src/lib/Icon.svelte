<script lang="ts" module>
  /** Drawn with one line on a grid of 24. */
  const icons = {
    learning: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM10 8.5l5.5 3.5-5.5 3.5z',
    team: 'M12 8.5a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM5.5 21.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM18.5 21.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM12 8.5v4M5.5 16.5v-4h13v4',
    course: 'M5 4.5h11a3 3 0 0 1 3 3v12H8a3 3 0 0 1-3-3zM5 16.5a3 3 0 0 1 3-3h11',
    group: 'M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM2.5 20a6.5 6.5 0 0 1 13 0M16 4.3a3.5 3.5 0 0 1 0 6.4M18 14.3a6.5 6.5 0 0 1 3.5 5.7',
    user: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4.5 20.5a7.5 7.5 0 0 1 15 0',
    report: 'M4 20h16M7 16v-5M12 16V5M17 16V9',
    settings:
      'M4 7h9M17 7h3M4 17h3M11 17h9M15 9.2a2.2 2.2 0 1 0 0-4.4 2.2 2.2 0 0 0 0 4.4zM9 19.2a2.2 2.2 0 1 0 0-4.4 2.2 2.2 0 0 0 0 4.4z',
    menu: 'M4 7h16M4 12h16M4 17h16',
    expand: 'M8 9.5l4-4 4 4M8 14.5l4 4 4-4',
    calendar: 'M4 6h16v14H4zM4 10.5h16M8 3.5V7M16 3.5V7',
    bell: 'M6 16.5V11a6 6 0 0 1 12 0v5.5l1.5 1.5h-15zM10 20.5h4',
    clock: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7.5V12l3 2',
    plus: 'M12 5v14M5 12h14',
    close: 'M6 6l12 12M18 6L6 18',
    check: 'M5 12.5l4.5 4.5L19 7.5',
    search: 'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM16.2 16.2l4.3 4.3',
    download: 'M12 4v11M7 10.5l5 5 5-5M5 20h14',
    trash: 'M4.5 7h15M9.5 7V4.5h5V7M6.5 7l.8 12.5h9.4L17.5 7M10 11v5M14 11v5',
    back: 'M19 12H5M11 6l-6 6 6 6',
    up: 'M12 19V5M6 11l6-6 6 6',
    down: 'M12 5v14M6 13l6 6 6-6',
    previous: 'M15 5l-7 7 7 7',
    next: 'M9 5l7 7-7 7',
  };
  export type IconName = keyof typeof icons;
</script>

<script lang="ts">
  let { name, size = 'size-[18px]', weight = 2 }: { name: IconName; size?: string; weight?: number } = $props();
</script>

<svg
  class="shrink-0 {size}"
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width={weight}
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"><path d={icons[name]} /></svg
>
