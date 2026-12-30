import { api } from './api.ts';

export type Brand = {
  branch?: string;
  ai?: boolean;
  scorm?: boolean;
  lti?: boolean;
  cmi5?: boolean;
  name: string;
  color: string;
  domain: string;
  logo: string | null;
  signup: { domains: string[] } | null;
  sso: ('google' | 'microsoft' | 'enterprise')[];
  assistants?: Assistants | null;
};
type Assistants = { names: string[]; url: string };

let current = $state<Brand>({ name: 'Open LMS', color: '#12695c', domain: '', logo: null, signup: null, sso: [] });

/** The name, color, domain and logo chosen in the settings. */
export const brand = {
  get name() {
    return current.name;
  },
  get color() {
    return current.color;
  },
  /** The address in emails, or empty when it is the one from the installation. */
  get scorm() { return !!current.scorm; },
  get lti() { return !!current.lti; },
  get cmi5() { return !!current.cmi5; },
  get ai() {
    return !!current.ai;
  },
  get main() {
    return (current.branch ?? 'main') === 'main';
  },
  get domain() {
    return current.domain;
  },
  get logo() {
    return current.logo;
  },
  /** The email domains that people can sign up with, or null when only administrators add users. */
  get signup() {
    return current.signup;
  },
  /** Where people can sign in as well. */
  get sso() {
    return current.sso;
  },
  /** The AI assistants that people can connect and the address for them, or null when there are none. */
  get assistants() {
    return current.assistants ?? null;
  },
  set(value: Brand) {
    current = value;
    document.documentElement.style.setProperty('--color-brand', value.color);
    const icon = document.querySelector('link[rel=icon]')!;
    const href = value.logo ?? '/favicon.svg';
    // Setting the same address again would load the picture again.
    if (icon.getAttribute('href') !== href) icon.setAttribute('href', href);
    localStorage.setItem('brand', JSON.stringify(value));
  },
};

/** Pages wait for this only on the first visit. Later the last known brand is shown at once. */
export async function loadBrand() {
  const known = localStorage.getItem('brand');
  if (known) brand.set(JSON.parse(known));
  // A missing brand must not keep anyone from learning.
  const latest = api<Brand>('GET', '/api/branding').then(brand.set, () => {});
  if (!known) await latest;
}
