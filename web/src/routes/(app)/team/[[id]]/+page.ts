import { error } from '@sveltejs/kit';
import { ApiError, api, type TeamMember, type TeamPage } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params }) => {
  await parent();
  try {
    const [team, person] = await Promise.all([
      api<TeamPage>('GET', `/api/team?of=${params.id ?? ''}`),
      params.id ? api<TeamMember>('GET', `/api/team/${params.id}`) : null,
    ]);
    return { team, person };
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) error(404);
    throw err;
  }
};
