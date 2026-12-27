import { error } from '@sveltejs/kit';
import { ApiError, api, type CertificateTemplate } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params }) => {
  await parent();
  try {
    return { template: await api<CertificateTemplate>('GET', `/api/certificate-templates/${params.id}`) };
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) error(404);
    throw err;
  }
};
