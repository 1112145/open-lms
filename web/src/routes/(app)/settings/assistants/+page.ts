import { api } from '#lib/api.ts';
import type { PageLoad } from './$types';

export type App = { id: number; name: string; client_id: string; redirect_uri: string; created_at: string };
export type Settings = { address: string; assistants: string[]; write: boolean; apps: App[] };

export const load: PageLoad = async ({ parent }) => {
  await parent();
  return { settings: await api<Settings>('GET', '/api/settings/assistants') };
};
