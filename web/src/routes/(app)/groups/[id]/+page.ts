import { error } from '@sveltejs/kit';
import { ApiError, api, type GroupDetail } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params }) => {
  const { me } = await parent();
  if (!me.permissions.includes('groups.manage')) error(404);
  try {
    return { group: await api<GroupDetail>('GET', `/api/groups/${params.id}`) };
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) error(404);
    throw err;
  }
};
