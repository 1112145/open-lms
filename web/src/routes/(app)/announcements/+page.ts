import { api, type AnnouncementPage, type CurrentAnnouncement } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  const [first, { announcements }] = await Promise.all([
    api<AnnouncementPage>('GET', '/api/announcements'),
    api<{ announcements: CurrentAnnouncement[] }>('GET', '/api/my/announcements'),
  ]);
  return { first, announcements };
};
