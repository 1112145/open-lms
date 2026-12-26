import { error } from '@sveltejs/kit';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  const { me } = await parent();
  if (!me.permissions.includes('courses.edit')) error(404);
  return { everyone: me.permissions.includes('reports.view') };
};
