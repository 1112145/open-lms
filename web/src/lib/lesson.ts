import type { LessonKind } from './api.ts';
import { t } from './i18n.svelte.ts';

/** What lists call the type of a lesson. The content type is the one of its file. */
export function lessonType(kind: LessonKind, contentType: string): string {
  switch (kind) {
    case 'page':
      return t('type_page');
    case 'file':
      return t(contentType.startsWith('video/') ? 'type_video' : contentType.startsWith('audio/') ? 'type_audio' : 'type_file');
    case 'embed':
      return t('type_embed');
    case 'assignment':
      return t('type_assignment');
    case 'quiz':
    case 'survey':
      return t(`kind_${kind}`);
    case 'cmi5':
      return kind;
    default:
      return kind.toUpperCase();
  }
}
