import { api, type MyCourseItem, type MyPath } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  return api<{ courses: MyCourseItem[]; paths: MyPath[] }>('GET', '/api/my/courses');
};
