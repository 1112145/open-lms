import { t } from './i18n.svelte.ts';
import { en, type MessageKey } from './messages.ts';

export type Role = 'admin' | 'instructor' | 'learner';
export const roles: Role[] = ['learner', 'instructor', 'admin'];

export type Me = {
  id: number;
  email: string;
  name: string;
  role: Role;
  locale: 'en' | 'vi';
  permissions: ('users.manage' | 'groups.manage' | 'courses.edit' | 'courses.edit_any' | 'reports.view' | 'settings.manage')[];
};

export type User = {
  id: number;
  email: string;
  name: string;
  role: Role;
  disabled: boolean;
  invited: boolean;
  created_at: string;
};

export type UserPage = { users: User[]; next: number | null };

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
  ) {
    super(code);
  }
}

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  const json = body !== undefined && !(body instanceof Blob);
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers: json ? { 'Content-Type': 'application/json' } : {},
      body: json ? JSON.stringify(body) : (body as Blob | undefined),
    });
  } catch {
    throw new ApiError(0, 'offline');
  }
  if (res.ok) return (res.status === 204 ? undefined : await res.json()) as T;
  const data = await res.json().catch(() => ({}));
  throw new ApiError(res.status, data.error ?? 'server_error');
}

export function errorText(err: unknown): string {
  const key = `error_${err instanceof ApiError ? err.code : 'server_error'}`;
  return t(key in en ? (key as MessageKey) : 'error_server_error');
}

export type Person = { id: number; name: string; email: string };
export type Group = { id: number; name: string; members: number };
export type GroupDetail = {
  id: number;
  name: string;
  members: Person[];
  next: number | null;
  courses: { id: number; title: string; due_at: string | null }[];
};

export type LessonKind = 'page' | 'file' | 'embed' | 'quiz';
export type FileInfo = { id: string; name: string; content_type: string };
type LessonBase = {
  id: number;
  title: string;
  kind: LessonKind;
  body: string;
  url: string;
  file: FileInfo | null;
  must_play: boolean;
};
/** A lesson as its author sees it. */
export type Lesson = LessonBase & { quiz: QuizSettings | null };
/** A lesson as a learner sees it. */
export type OpenLesson = LessonBase & { quiz: MyQuiz | null };

export type QuestionType = 'single' | 'multiple' | 'true_false' | 'gap' | 'match' | 'order';
export type Question = {
  id: number;
  type: QuestionType;
  prompt: string;
  options?: string[];
  correct?: number[];
  matches?: string[];
  accepted?: string[][];
};
/** Marks a gap in the text of a question. */
export const blank = '___';
export type QuizSettings = {
  question_ids: number[];
  draw: number;
  shuffle: boolean;
  time_limit: number;
  max_attempts: number;
  pass_score: number;
  show_answers: boolean;
};
export type AttemptItem = {
  id: number;
  started_at: string;
  submitted_at: string | null;
  score: number | null;
  passed: boolean;
};
export type MyQuiz = {
  questions: number;
  time_limit: number;
  pass_score: number;
  max_attempts: number;
  used: number;
  attempts: AttemptItem[];
};
export type Answer = { choices: number[] | null; texts: string[] | null };
export type Attempt = AttemptItem & {
  seconds_left: number | null;
  questions: { type: QuestionType; prompt: string; options: string[]; matches: string[] }[];
  answers: Answer[];
  review: { points: number; solution: string[] }[] | null;
};

export type CourseItem = {
  id: number;
  title: string;
  category: string;
  owner_name: string;
  published: boolean;
  updated_at: string;
};
export type CoursePage = { courses: CourseItem[]; next: number | null };
export type Chapter = { id: number; title: string; lessons: { id: number; title: string; kind: LessonKind }[] };
export type Course = {
  id: number;
  title: string;
  description: string;
  category: string;
  ordered: boolean;
  published_at: string | null;
  changed: boolean;
  chapters: Chapter[];
};
export type Learner = Person & {
  lessons_done: number;
  assigned_at: string;
  due_at: string | null;
  completed_at: string | null;
};
export type LearnerPage = { lesson_count: number; learners: Learner[]; next: number | null };

export type MyCourseItem = {
  id: number;
  title: string;
  description: string;
  lesson_count: number;
  lessons_done: number;
  due_at: string | null;
  completed_at: string | null;
  category: string;
};
export type MyLesson = {
  id: number;
  chapter_title: string;
  title: string;
  kind: LessonKind;
  done: boolean;
  locked: boolean;
};
export type MyCourse = {
  id: number;
  title: string;
  description: string;
  last_lesson_id: number | null;
  due_at: string | null;
  completed_at: string | null;
  lessons: MyLesson[];
};

/** Uploads a file and reports progress from 0 to 1. */
export async function upload(file: File, onprogress: (part: number) => void): Promise<FileInfo> {
  const { id, upload } = await api<{ id: string; upload: { url: string; headers: Record<string, string> } }>(
    'POST',
    '/api/files',
    { name: file.name, content_type: file.type || 'application/octet-stream', size: file.size },
  );
  // fetch cannot report how much has been sent.
  await new Promise<void>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('PUT', upload.url);
    for (const [name, value] of Object.entries(upload.headers)) xhr.setRequestHeader(name, value);
    xhr.upload.onprogress = (e) => onprogress(e.loaded / e.total);
    xhr.onload = () => (xhr.status < 300 ? resolve() : reject(new ApiError(xhr.status, 'upload_failed')));
    xhr.onerror = () => reject(new ApiError(0, 'upload_failed'));
    xhr.send(file);
  });
  return api<FileInfo>('POST', `/api/files/${id}/finish`);
}
