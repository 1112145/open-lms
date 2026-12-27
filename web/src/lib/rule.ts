import { t } from './i18n.svelte.ts';

export const triggers = ['account', 'group', 'course', 'path'] as const;
export const gifts = ['course', 'path', 'group'] as const;

/** Something that happens on its own, for example a course that is assigned to new members of a group. */
export type Rule = {
  id: number;
  on: { type: (typeof triggers)[number]; id: number; name: string };
  give: { type: (typeof gifts)[number]; id: number; name: string };
};

export const describeRule = ({ on, give }: Rule) => `${t(`when_${on.type}`, on)}, ${t(`then_${give.type}`, give)}`;
