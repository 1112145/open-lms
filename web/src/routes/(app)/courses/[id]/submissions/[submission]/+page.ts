import { error } from '@sveltejs/kit';
import { ApiError, api, type Submission } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params }) => {
  const { me } = await parent();
  if (!me.permissions.includes('courses.edit')) error(404);
  const path = `/api/courses/${params.id}/submissions/${params.submission}`;
  try {
    return { courseId: Number(params.id), id: Number(params.submission), path, submission: await api<Submission>('GET', path) };
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) error(404);
    throw err;
  }
};
