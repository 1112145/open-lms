import { error } from '@sveltejs/kit';
import { api, type Signup, type UserPage } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  const { me } = await parent();
  if (!me.permissions.includes('users.manage')) error(404);
  const [first, { signups }] = await Promise.all([
    api<UserPage>('GET', '/api/users'),
    api<{ signups: Signup[] }>('GET', '/api/signups'),
  ]);
  return { first, signups };
};
