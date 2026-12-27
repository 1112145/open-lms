import { api, type Reminders } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  return { reminders: await api<Reminders>('GET', '/api/settings/reminders') };
};
