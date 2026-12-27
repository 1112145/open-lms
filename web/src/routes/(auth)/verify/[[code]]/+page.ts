import { api, type CheckedCertificate } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params }): Promise<{ found?: CheckedCertificate; failure?: unknown }> => {
  await parent();
  if (!params.code) return {};
  try {
    return { found: await api<CheckedCertificate>('GET', `/api/certificates/${encodeURIComponent(params.code)}`) };
  } catch (failure) {
    return { failure };
  }
};
