<script lang="ts">
  type Course = { id: number; title: string; lessons: number; done: number };
  const load = async (): Promise<Course[]> => (await fetch('/api/users/1/dashboard')).json();
</script>
<h1 class="text-xl font-semibold p-4">My courses</h1>
{#await load() then courses}
  <ul class="grid gap-2 p-4">{#each courses as c (c.id)}<li class="border rounded p-3">{c.title}: {c.done}/{c.lessons}</li>{/each}</ul>
{/await}
