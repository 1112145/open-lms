import { error, redirect } from '@sveltejs/kit';
import { ApiError, api, type MyCourse } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params }) => {
  await parent();
  try {
    const course = await api<MyCourse>('GET', `/api/my/courses/${params.id}`);
    if (!course.waits_for.length) redirect(302, `/learn/${params.id}`);
    return { course };
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) error(404);
    throw err;
  }
};
