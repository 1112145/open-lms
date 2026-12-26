import { error } from '@sveltejs/kit';
import { api, type UserPage } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  const { me } = await parent();
  if (!me.permissions.includes('users.manage')) error(404);
  return { first: await api<UserPage>('GET', '/api/users') };
};
