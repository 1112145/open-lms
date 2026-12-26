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
  permissions: 'users.manage'[];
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
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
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
