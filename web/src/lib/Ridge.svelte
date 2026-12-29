<script lang="ts" module>
  /** Hills with a line along the top, on a grid of 328 by 132. */
  const ridges = [
    {
      colors: ['#12695c', '#0c3b34', '#ffb45e'],
      line: 'M0 112C20 110 28 96 41 94C66 90 76 106 92 100C108 94 112 62 123 60C142 56 148 84 168 82C184 80 192 50 205 48C226 44 230 70 250 64C266 58 274 32 287 30C302 28 314 38 328 36',
    },
    {
      colors: ['#ffc988', '#f29a3a', '#0c3b34'],
      line: 'M0 104C12 90 20 78 32 78C46 78 48 98 62 98C76 98 80 66 94 66C108 66 110 90 124 90C138 90 142 52 156 52C170 52 172 80 186 80C200 80 204 40 220 40C234 40 238 70 252 70C268 70 278 26 296 26C310 26 318 36 328 34',
    },
    {
      colors: ['#bfe0d8', '#7dbbad', '#0c3b34'],
      line: 'M0 96C40 94 60 70 96 72C140 74 150 100 190 92C236 82 250 44 290 46C306 47 318 54 328 56',
    },
    {
      colors: ['#0c3b34', '#12695c', '#bfe0d8'],
      line: 'M0 56C46 54 64 84 110 86C160 88 176 58 220 62C264 66 280 98 328 100',
    },
    {
      colors: ['#ffe3bd', '#ffc27a', '#12695c'],
      line: 'M0 110C26 108 34 88 54 84C74 80 84 92 102 82C122 70 128 54 150 54C172 54 178 72 200 64C222 56 228 34 250 32C274 30 286 50 328 24',
    },
    {
      colors: ['#2c8474', '#12695c', '#ffe3bd'],
      line: 'M0 74C30 72 44 40 74 42C104 44 112 96 146 98C180 100 190 48 224 46C256 44 270 82 328 78',
    },
  ];
</script>

<script lang="ts">
  /** The picture of a course. The same course always gets the same one. */
  let { id = 0, size = 'h-[132px]' }: { id?: number; size?: string } = $props();

  let { colors, line } = $derived(ridges[id % ridges.length]!);
</script>

<svg class="block w-full {size}" viewBox="0 0 328 132" preserveAspectRatio="none" aria-hidden="true" style:background={colors[0]}>
  <path d="{line}V132H0Z" fill={colors[1]} />
  <path d={line} fill="none" stroke={colors[2]} stroke-width="3" vector-effect="non-scaling-stroke" />
</svg>
