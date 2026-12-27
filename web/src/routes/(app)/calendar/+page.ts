import { api, type Certificate, type MyCourseItem, type MyPath } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  const [{ courses, paths }, { certificates }] = await Promise.all([
    api<{ courses: MyCourseItem[]; paths: MyPath[] }>('GET', '/api/my/courses'),
    api<{ certificates: Certificate[] }>('GET', '/api/my/certificates'),
  ]);
  return { courses, paths, certificates };
};
