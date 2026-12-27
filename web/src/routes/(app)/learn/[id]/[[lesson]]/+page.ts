import { error, redirect } from '@sveltejs/kit';
import { ApiError, api, type MyCourse, type OpenLesson } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params }) => {
  await parent();
  const path = `/api/my/courses/${params.id}`;
  try {
    const course = await api<MyCourse>('GET', path);
    if (course.waits_for.length) redirect(302, `/learn/${params.id}/locked`);
    if (!params.lesson) {
      // Continue where the learner stopped, or at the first lesson that is still open.
      const next =
        course.lessons.find((l) => l.id === course.last_lesson_id && !l.locked) ??
        course.lessons.find((l) => !l.done) ??
        course.lessons[0];
      if (!next) error(404);
      redirect(302, `/learn/${params.id}/${next.id}`);
    }
    return { course, lesson: await api<OpenLesson>('GET', `${path}/lessons/${params.lesson}`) };
  } catch (err) {
    if (err instanceof ApiError && err.code === 'lesson_locked') redirect(302, `/learn/${params.id}`);
    if (err instanceof ApiError && err.status === 404) error(404);
    throw err;
  }
};
