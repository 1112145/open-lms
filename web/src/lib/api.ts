import { t } from './i18n.svelte.ts';
import { en, type MessageKey } from './messages.ts';
import type { ProgressRow } from './ProgressTable.svelte';

export type Role = 'admin' | 'instructor' | 'learner';
export const roles: Role[] = ['learner', 'instructor', 'admin'];

export type Me = {
  id: number;
  email: string;
  name: string;
  role: Role;
  locale: 'en' | 'vi';
  permissions: ('users.manage' | 'groups.manage' | 'courses.edit' | 'courses.edit_any' | 'reports.view' | 'announcements.manage' | 'settings.manage')[];
  has_team: boolean;
  has_certificates: boolean;
};

export type User = {
  custom_role_id: number | null;
  id: number;
  email: string;
  name: string;
  role: Role;
  disabled: boolean;
  invited: boolean;
  created_at: string;
  manager: { id: number; name: string } | null;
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
/** With the names of up to three people in the group. */
export type GroupItem = Group & { first_members: string[] };
export type GroupDetail = {
  id: number;
  name: string;
  members: Person[];
  next: number | null;
  courses: { id: number; title: string; due_at: string | null }[];
  paths: { id: number; name: string; due_at: string | null }[];
};

export type LessonKind = 'page' | 'file' | 'embed' | 'quiz' | 'survey' | 'assignment' | 'scorm' | 'lti' | 'cmi5';
/** What pages show instead of the file itself. While the server makes it, this is "waiting". */
export type FileView = '' | 'waiting' | 'failed' | 'pdf' | 'hls';
export type FileInfo = { id: string; name: string; content_type: string; view: FileView };
/** The texts of a video in one language. */
export type Subtitles = { language: string; file_id: string; name: string };
type LessonBase = {
  id: number;
  title: string;
  kind: LessonKind;
  body: string;
  url: string;
  /** Plays a video of Open VOD, for this person and for a limited time. */
  player_url?: string;
  file: FileInfo | null;
  must_play: boolean;
  survey: Survey | null;
  subtitles: Subtitles[] | null;
};
/** A lesson as its author sees it. */
export type Lesson = LessonBase & { quiz: QuizSettings | null; assignment: Assignment | null };
/** A lesson as a learner sees it. */
export type OpenLesson = LessonBase & { quiz: MyQuiz | null; assignment: MyAssignment | null };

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

export type SurveyType = 'rating' | 'single' | 'multiple' | 'text';
/** The id is 0 until a new question has been saved. */
export type SurveyQuestion = { id: number; type: SurveyType; prompt: string; options: string[]; required: boolean };
export type Survey = { anonymous: boolean; questions: SurveyQuestion[] };
export type SurveyResult = {
  lesson_id: number;
  title: string;
  anonymous: boolean;
  responses: number;
  questions: {
    id: number;
    type: SurveyType;
    prompt: string;
    answered: number;
    average: number | null;
    counts: { value: string; count: number }[];
    /** Not all of them when there are many. */
    texts: { text: string; name: string; submitted_at: string | null }[];
  }[];
};

/** Whether learners can hand in text, files, or both, and what they need to pass. */
export type Assignment = { text: boolean; files: boolean; pass_score: number };
export type WorkFile = FileInfo & { size: number };
/** What a learner has handed in. The score is null while it waits for a grade. */
export type Work = {
  id: number;
  submitted_at: string;
  text: string;
  files: WorkFile[];
  graded_at: string | null;
  graded_by: string;
  score: number | null;
  passed: boolean;
  feedback: string;
  /** Handed in before the course was assigned again. */
  archived: boolean;
};
/** The newest work comes first. */
export type MyAssignment = Assignment & { work: Work[] };
export type SubmissionPage = {
  submissions: (Pick<Work, 'id' | 'submitted_at' | 'score' | 'passed'> & { lesson: string; name: string; email: string })[];
  next: number | null;
};
export type Submission = { lesson: string; instructions: string; pass_score: number; learner: Person; work: Work[] };

export type CourseItem = {
  id: number;
  title: string;
  category: string;
  owner_name: string;
  published: boolean;
  updated_at: string;
  /** How many the draft has. */
  lessons: number;
  /** How much work waits for a grade. */
  waiting: number;
};
export type CourseRef = { id: number; title: string };
export type CoursePage = { courses: CourseItem[]; next: number | null };
export type Chapter = { id: number; title: string; lessons: { id: number; title: string; kind: LessonKind; content_type: string }[] };
export type Course = {
  needs_review: boolean;
  translations: CourseRef[];
  id: number;
  title: string;
  description: string;
  category: string;
  owner_name: string;
  ordered: boolean;
  certificate_id: number | null;
  valid_months: number | null;
  reassign_days: number | null;
  /** Courses to complete first. */
  requires: CourseRef[];
  due_days: number | null;
  published_at: string | null;
  changed: boolean;
  /** How much work waits for a grade. */
  waiting: number;
  chapters: Chapter[];
};
/** Someone who has a course or a learning path. */
export type Assigned = Person & {
  assigned_at: string;
  due_at: string | null;
  completed_at: string | null;
  /** Work waits for a grade. Until then the course is not overdue. */
  handed_in?: boolean;
  certificate?: string;
};
export type Learner = Assigned & { lessons_done: number };

export type PathItem = { id: number; name: string; owner_name: string; courses: number };
export type Path = {
  id: number;
  name: string;
  description: string;
  ordered: boolean;
  due_days: number | null;
  courses: CourseRef[];
};
export type PathLearner = Assigned & { courses: number; courses_done: number };

export type TeamPage = { rows: (ProgressRow & { disabled: boolean; reports: number })[]; next: number | null };
export type TeamMember = Person & {
  courses: Pick<MyCourseItem, 'id' | 'title' | 'lesson_count' | 'lessons_done' | 'due_at' | 'completed_at' | 'handed_in' | 'certificate'>[];
  paths: MyPath[];
};

export type SignUpSettings = { open: boolean; domains: string[]; approval: boolean };

/** Someone who waits for an administrator to approve their account. */
export type Signup = { id: number; name: string; email: string; confirmed_at: string };

export type Reminders = { days: number[]; overdue_every: number; from_hour: number; time_zone: string };

export type MyCourseItem = {
  id: number;
  title: string;
  description: string;
  lesson_count: number;
  lessons_done: number;
  due_at: string | null;
  completed_at: string | null;
  /** Work waits for a grade. Until then the course is not overdue. */
  handed_in: boolean;
  category: string;
  /** The code of the certificate, or empty. */
  certificate: string;
  /** Set when the course was assigned again because an earlier certificate expires then. */
  renew_before: string | null;
  /** What has to be completed before this course opens. */
  waits_for: CourseRef[];
};
/** A learning path as a learner sees it. */
export type MyPath = {
  id: number;
  name: string;
  description: string;
  ordered: boolean;
  due_at: string | null;
  completed_at: string | null;
  course_ids: number[];
};
export type Certificate = { code: string; course_id: number; title: string; issued_at: string; expires_at: string | null };
/** What the first page shows until the user closes it. */
export type CurrentAnnouncement = { id: number; title: string; body: string; created_at: string };
export type Announcement = CurrentAnnouncement & {
  ends_at: string;
  // Only administrators see whom it is for. Without both, the groups have been deleted.
  everybody?: true;
  groups?: { id: number; name: string }[];
};
export type AnnouncementPage = { announcements: Announcement[]; next: number | null };
export type CheckedCertificate = { code: string; name: string; course: string; issued_at: string; expires_at: string | null };

/** Something on a certificate. Positions and widths are in millimeters, the size in points. */
export type Block = {
  kind: 'text' | 'picture' | 'qr';
  x: number;
  y: number;
  width: number;
  text: string;
  font: 'sans' | 'serif' | '';
  bold: boolean;
  align: 'left' | 'center' | 'right' | '';
  color: string;
  size: number;
  picture: string | null;
};
export type CertificateDesign = {
  landscape: boolean;
  locale: 'en' | 'vi';
  frame: string;
  background: string | null;
  blocks: Block[];
};
export type CertificateTemplate = {
  id: number;
  name: string;
  design: CertificateDesign;
  /** What to show for each placeholder while editing, by language. */
  samples: Record<'en' | 'vi', Record<string, string>>;
};
export type MyLesson = {
  id: number;
  chapter_title: string;
  title: string;
  kind: LessonKind;
  /** The one of the file, if the lesson has a file. */
  content_type: string;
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
  handed_in: boolean;
  certificate: string;
  renew_before: string | null;
  waits_for: CourseRef[];
  lessons: MyLesson[];
};

type UploadTarget = { url: string; headers: Record<string, string>; parts: boolean };

/** Uploads a file and reports progress from 0 to 1. Learners announce theirs at another address. */
export async function upload(file: File, onprogress: (part: number) => void, announce = '/api/files'): Promise<FileInfo> {
  const { id, upload } = await api<{ id: string; upload: UploadTarget }>('POST', announce, {
    name: file.name,
    content_type: file.type || 'application/octet-stream',
    size: file.size,
  });
  const report = (bytes: number) => onprogress(bytes / file.size);
  await (upload.parts ? sendParts(upload, file, report) : send(upload, upload.url, file, report));
  return api<FileInfo>('POST', `/api/files/${id}/finish`);
}

function send({ headers }: UploadTarget, url: string, body: Blob, onprogress: (bytes: number) => void): Promise<void> {
  // fetch cannot report how much has been sent.
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('PUT', url);
    for (const [name, value] of Object.entries(headers)) xhr.setRequestHeader(name, value);
    xhr.upload.onprogress = (e) => onprogress(e.loaded);
    xhr.onload = () => (xhr.status < 300 ? resolve() : reject(new ApiError(xhr.status, 'upload_failed')));
    xhr.onerror = () => reject(new ApiError(0, 'upload_failed'));
    xhr.send(body);
  });
}

const KB = 1024;
const MB = 1024 * KB;

/**
 * Sends a file in parts, because proxies often limit the size and duration of a request. The parts
 * grow until one takes about ten seconds. A part that fails is sent again in smaller pieces.
 */
async function sendParts(target: UploadTarget, file: File, onprogress: (bytes: number) => void) {
  let size = 256 * KB;
  let largest = 32 * MB;
  let failures = 0;
  for (let offset = 0; offset < file.size; ) {
    const part = file.slice(offset, offset + size);
    const start = performance.now();
    try {
      await send(target, `${target.url}?offset=${offset}`, part, (bytes) => onprogress(offset + bytes));
    } catch (err) {
      const { status } = err as ApiError;
      const temporary = [0, 408, 413, 429].includes(status) || status >= 500;
      if (!temporary || ++failures > 5) throw err;
      size = Math.max(Math.round(size / 4), 64 * KB);
      // A proxy does not accept requests as large as this one.
      if (status === 413) largest = size;
      await new Promise((resolve) => setTimeout(resolve, 1000 * 2 ** (failures - 1)));
      continue;
    }
    failures = 0;
    offset += part.size;
    const seconds = (performance.now() - start) / 1000;
    size = Math.round(Math.min(Math.max(size * Math.min(10 / seconds, 4), 64 * KB), largest));
  }
}

export type Meeting = {
  id: number; course_id: number; title: string; starts_at: string; minutes: number;
  provider: 'link' | 'zoom' | 'teams'; join_url: string; attended: boolean;
};
