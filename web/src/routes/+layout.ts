import { loadBrand } from '#lib/brand.svelte.ts';
import { i18n } from '#lib/i18n.svelte.ts';

export const ssr = false;

export async function load() {
  i18n.restore();
  await loadBrand();
}
