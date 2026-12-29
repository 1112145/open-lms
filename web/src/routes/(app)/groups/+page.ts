import { error } from '@sveltejs/kit';
import { api, type GroupItem } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  const { me } = await parent();
  if (!me.permissions.includes('groups.manage')) error(404);
  return api<{ groups: GroupItem[] }>('GET', '/api/groups');
};
