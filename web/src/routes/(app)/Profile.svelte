<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '#lib/api.ts';
  import { t } from '#lib/i18n.svelte.ts';
  type Profile = {
    enabled: boolean;
    leaders: { mine: boolean; place: number; name: string; points: number; finished: number }[];
    skills: { name: string; earned: boolean; courses: { id: number; title: string }[] }[];
  };
  let profile = $state<Profile>();
  let mine = $derived(profile?.leaders.find((l) => l.mine));
  onMount(() => { void api<Profile>('GET', '/api/my/profile').then((p) => (profile = p)).catch(() => {}); });
</script>

{#if profile?.skills.length}
  <details class="mt-5 rounded-lg border border-stone-300 bg-white px-5 py-4">
    <summary class="cursor-pointer font-semibold">{t('my_skills')}</summary>
    {#each profile.skills as skill (skill.name)}
      <p class="mt-3 font-medium">{skill.name} · {t(skill.earned ? 'skill_earned' : 'skill_suggest')}</p>
      {#each skill.courses as course (course.id)}
        <a class="link mr-4 inline-block" href="/learn/{course.id}">{course.title}</a>
      {/each}
    {/each}
  </details>
{/if}
{#if profile?.enabled}
  <details class="mt-5 rounded-lg border border-stone-300 bg-white px-5 py-4">
    <summary class="cursor-pointer font-semibold">{t('leaderboard')} · {t('level_points', { level: 1 + Math.floor((mine?.points ?? 0) / 500), points: mine?.points ?? 0 })}</summary>
    <p class="my-3 text-sm text-stone-600">{t('scoring_hint')}</p>
    <div class="flex flex-wrap gap-2">
      {#each [1, 5, 10] as count (count)}
        <span class="rounded-full px-3 py-1 text-sm {(mine?.finished ?? 0) >= count ? 'bg-brand-soft font-semibold text-brand-dark' : 'bg-stone-100 text-stone-500'}">
          {(mine?.finished ?? 0) >= count ? '★' : '☆'} {t('badge_courses', { count })}
        </span>
      {/each}
    </div>
    <ol class="mt-4 divide-y divide-stone-200">
      {#each profile.leaders as row (row.place)}
        <li class="flex gap-3 py-2 tabular-nums {row.mine ? 'font-semibold text-brand-dark' : ''}">
          <span>{row.place}.</span><span class="grow">{row.name}</span><span>{row.points}</span>
        </li>
      {/each}
    </ol>
  </details>
{/if}
