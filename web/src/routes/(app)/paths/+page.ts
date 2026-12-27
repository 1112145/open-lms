import { error } from '@sveltejs/kit';
import { api, type PathItem } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  const { me } = await parent();
  if (!me.permissions.includes('courses.edit')) error(404);
  return api<{ paths: PathItem[] }>('GET', '/api/paths');
};
