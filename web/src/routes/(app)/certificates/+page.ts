import { api, type Certificate } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  return api<{ certificates: Certificate[] }>('GET', '/api/my/certificates');
};
