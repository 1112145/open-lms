import { error } from '@sveltejs/kit';
import { ApiError, api, type Path } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params }) => {
  const { me } = await parent();
  if (!me.permissions.includes('courses.edit')) error(404);
  try {
    return { path: await api<Path>('GET', `/api/paths/${params.id}`) };
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) error(404);
    throw err;
  }
};
