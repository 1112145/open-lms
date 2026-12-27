import { error } from '@sveltejs/kit';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async ({ parent }) => {
  const { me } = await parent();
  if (!me.permissions.includes('settings.manage')) error(404);
};
