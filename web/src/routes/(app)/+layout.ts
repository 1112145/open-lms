import { redirect } from '@sveltejs/kit';
import { ApiError, api, type Me } from '#lib/api.ts';
import { i18n } from '#lib/i18n.svelte.ts';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async ({ parent }) => {
  await parent();
  try {
    const me = await api<Me>('GET', '/api/me');
    i18n.set(me.locale);
    return { me };
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) redirect(302, '/login');
    throw err;
  }
};
