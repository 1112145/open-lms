import { error } from '@sveltejs/kit';
import { api } from '#lib/api.ts';
import { brand, type Brand } from '#lib/brand.svelte.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
  const { me } = await parent();
  if (!me.permissions.includes('settings.manage')) error(404);
  // The form must not start from an older copy, or saving it would undo someone else's change.
  brand.set(await api<Brand>('GET', '/api/branding'));
};
