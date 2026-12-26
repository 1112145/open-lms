import { i18n } from '#lib/i18n.svelte.ts';

export const ssr = false;

export function load() {
  i18n.restore();
}
