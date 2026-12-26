import { api, type MyCourseItem } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  return api<{ courses: MyCourseItem[] }>('GET', '/api/my/courses');
};
