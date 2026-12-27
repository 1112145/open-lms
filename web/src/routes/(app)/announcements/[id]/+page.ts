import { error } from '@sveltejs/kit';
import { ApiError, api, type Announcement } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params }) => {
  const { me } = await parent();
  if (!me.permissions.includes('announcements.manage')) error(404);
  if (params.id === 'new') return { announcement: null };
  try {
    return { announcement: await api<Announcement>('GET', `/api/announcements/${params.id}`) };
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) error(404);
    throw err;
  }
};
