import { api, type CurrentAnnouncement, type MyCourseItem, type MyPath } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  const [mine, { announcements }] = await Promise.all([
    api<{ courses: MyCourseItem[]; paths: MyPath[] }>('GET', '/api/my/courses'),
    api<{ announcements: CurrentAnnouncement[] }>('GET', '/api/my/announcements'),
  ]);
  return { ...mine, announcements };
};
