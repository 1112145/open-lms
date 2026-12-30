import { en, vi, type MessageKey } from './messages.ts';

export type Locale = 'en' | 'vi';

let current = $state<Locale>('en');

export const i18n = {
  get locale() {
    return current;
  },
  set(locale: Locale) {
    current = locale;
    document.documentElement.lang = locale;
    localStorage.setItem('locale', locale);
  },
  /** Before anyone signs in, use the language chosen last time on this device, or the browser's. */
  restore() {
    const known = localStorage.getItem('locale') ?? navigator.language;
    i18n.set(known.startsWith('vi') ? 'vi' : 'en');
  },
};

export function t(key: MessageKey, values: Record<string, string | number> = {}): string {
  return fill((current === 'vi' ? vi : en)[key], values);
}

/** Puts values into a text at their names, such as {name}. */
export function fill(text: string, values: Record<string, string | number>): string {
  return text.replace(/\{(\w+)\}/g, (_, name) => String(values[name]));
}

/** The name of a language, such as vi, in this or another language. */
export function languageName(code: string, inLanguage: string = current): string {
  const name = new Intl.DisplayNames([inLanguage], { type: 'language' }).of(code) ?? code;
  return name.charAt(0).toUpperCase() + name.slice(1);
}

export function formatTime(iso: string): string {
  return new Date(iso).toLocaleString(current === 'vi' ? 'vi-VN' : 'en-GB', { dateStyle: 'medium', timeStyle: 'short' });
}

export function formatSize(bytes: number): string {
  const mb = bytes / 1024 / 1024;
  if (mb < 1) return `${Math.ceil(bytes / 1024)} KB`;
  return `${mb.toLocaleString(current === 'vi' ? 'vi-VN' : 'en-GB', { maximumFractionDigits: 1 })} MB`;
}

export function formatDate(iso: string): string {
  const date = new Date(iso);
  // Vietnamese has no short names for months.
  return current === 'vi'
    ? date.toLocaleDateString('vi-VN', { day: '2-digit', month: '2-digit', year: 'numeric' })
    : date.toLocaleDateString('en-GB', { dateStyle: 'medium' });
}
