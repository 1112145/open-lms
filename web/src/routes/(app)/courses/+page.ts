import { error } from '@sveltejs/kit';
import { api, type CoursePage } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  const { me } = await parent();
  if (!me.permissions.includes('courses.edit')) error(404);
  return { first: await api<CoursePage>('GET', '/api/courses') };
};
