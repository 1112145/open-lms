import { i18n } from './i18n.svelte.ts';

/** The assistants that the server knows, in the order in which pages show them. */
export const assistants = ['claude', 'chatgpt', 'gemini', 'computer'] as const;
export type Assistant = (typeof assistants)[number];

const names: Record<string, string> = { claude: 'Claude', chatgpt: 'ChatGPT', gemini: 'Gemini' };

/** The name of an assistant, or of an app that an administrator has added. */
export function assistantName(id: string, inSentence = false): string {
  if (id !== 'computer') return names[id] ?? id;
  if (i18n.locale === 'vi') return inSentence ? 'ứng dụng trên máy tính' : 'Ứng dụng trên máy tính';
  return inSentence ? 'an app on a computer' : 'App on a computer';
}
