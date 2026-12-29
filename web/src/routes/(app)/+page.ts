import { api, type Certificate, type CurrentAnnouncement, type Meeting, type MyCourse, type MyCourseItem, type MyPath } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  const [mine, { announcements }, { certificates }, { meetings }] = await Promise.all([
    api<{ courses: MyCourseItem[]; paths: MyPath[] }>('GET', '/api/my/courses'),
    api<{ announcements: CurrentAnnouncement[] }>('GET', '/api/my/announcements'),
    api<{ certificates: Certificate[] }>('GET', '/api/my/certificates'),
    api<{ meetings: Meeting[] }>('GET', '/api/my/meetings'),
  ]);
  return { ...mine, announcements, certificates, meetings, current: await currentCourse(mine.courses) };
};

/** Finds the course to go on with, and in it the lesson where the learner stopped or the first one that is open. */
async function currentCourse(courses: MyCourseItem[]): Promise<{ course: MyCourse; at: number } | undefined> {
  const next = courses.find((c) => !c.completed_at && !c.handed_in && !c.waits_for.length);
  if (!next) return;
  const course = await api<MyCourse>('GET', `/api/my/courses/${next.id}`);
  const open = course.lessons.filter((l) => !l.done && !l.locked);
  const lesson = open.find((l) => l.id === course.last_lesson_id) ?? open[0];
  return lesson && { course, at: course.lessons.indexOf(lesson) };
}
