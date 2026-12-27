import { api } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  return api<{ templates: { id: number; name: string }[] }>('GET', '/api/certificate-templates');
};
