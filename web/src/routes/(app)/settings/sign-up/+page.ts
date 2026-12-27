import { api, type SignUpSettings } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  return { settings: await api<SignUpSettings>('GET', '/api/settings/sign-up') };
};
