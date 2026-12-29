import { api, type CoursePage, type Group, type PathItem, type Person } from './api.ts';
import { t } from './i18n.svelte.ts';

/** Something to choose in a Finder. */
export type Choice = { type: 'person' | 'group' | 'course' | 'path'; id: number; name: string; detail: string };

const search = async (query: string) => {
  const { people, groups } = await api<{ people: Person[]; groups: Group[] }>('GET', `/api/people?q=${encodeURIComponent(query)}`);
  return {
    people: people.map((p): Choice => ({ type: 'person', id: p.id, name: p.name, detail: p.email })),
    groups: groups.map((g): Choice => ({ type: 'group', id: g.id, name: g.name, detail: t('members_count', { count: g.members }) })),
  };
};

export const findPeople = async (query: string) => (await search(query)).people;
export const findGroups = async (query: string) => (await search(query)).groups;

export async function findPeopleAndGroups(query: string): Promise<Choice[]> {
  const { people, groups } = await search(query);
  return [...groups, ...people];
}

/** Match Vietnamese text with or without tone marks and crossed d. */
export const plain = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').replace(/đ/gi, 'd').toLowerCase();

/** Finds published courses that the user may assign. */
export async function findCourses(query: string): Promise<Choice[]> {
  const { courses } = await api<CoursePage>('GET', `/api/courses?q=${encodeURIComponent(query)}`);
  return courses.filter((c) => c.published).map((c) => ({ type: 'course', id: c.id, name: c.title, detail: c.category }));
}

export async function findPaths(query: string): Promise<Choice[]> {
  const { paths } = await api<{ paths: PathItem[] }>('GET', '/api/paths');
  return paths
    .filter((p) => plain(p.name).includes(plain(query.trim())))
    .map((p) => ({ type: 'path', id: p.id, name: p.name, detail: t('courses_count', { count: p.courses }) }));
}

export const ids = (chosen: Choice[], type: Choice['type']) => chosen.filter((c) => c.type === type).map((c) => c.id);
