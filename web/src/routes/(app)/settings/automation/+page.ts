import { api } from '#lib/api.ts';
import type { Rule } from '#lib/rule.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  await parent();
  return api<{ rules: Rule[] }>('GET', '/api/rules');
};
