import { api, ApiError, type Me } from '#lib/api.ts';
import { i18n } from '#lib/i18n.svelte.ts';
import type { PageLoad } from './$types';

// Sign-in help is public. Personalize links only when a session is available.
export const load: PageLoad = async ({ parent }) => {
  await parent();
  try {
    const me = await api<Me>('GET', '/api/me');
    i18n.set(me.locale);
    return { me };
  } catch (err) {
    if (err instanceof ApiError && (err.status === 401 || err.status === 0)) return { me: null };
    throw err;
  }
};
