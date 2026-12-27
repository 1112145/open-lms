import { api, type AnnouncementPage } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  return { first: await api<AnnouncementPage>('GET', '/api/announcements') };
};
