import type { MyCourseItem, MyPath } from './api.ts';

/** Reports whether everything that is left of a learning path waits for a grade. */
export function waitsForGrade(path: MyPath, courses: Pick<MyCourseItem, 'id' | 'completed_at' | 'handed_in'>[]): boolean {
  const open = courses.filter((c) => path.course_ids.includes(c.id) && !c.completed_at);
  return open.length > 0 && open.every((c) => c.handed_in);
}
