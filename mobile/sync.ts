export type Credentials = { origin: string; token: string };
export type Page = {
  course: number;
  lesson: number;
  title: string;
  text: string;
  revision: string;
  state: 'open' | 'pending' | 'done' | 'outdated';
};

export function credentials(url: string, code: string): Credentials {
  const origin = url.trim().replace(/\/$/, '');
  const token = code.trim();
  if (!/^https:\/\/[a-zA-Z0-9.-]+(:[0-9]+)?$/.test(origin) || !/^[\w-]{43}$/.test(token)) {
    throw new Error('Kiểm tra địa chỉ HTTPS và mã kết nối.');
  }
  return { origin: new URL(origin).origin, token };
}

export async function request(auth: Credentials, path: string, data?: object) {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 15000);
  try {
    const res = await fetch(auth.origin + '/api/mobile/' + path, {
      headers: { Authorization: 'Bearer ' + auth.token, 'Content-Type': 'application/json' },
      method: data ? 'POST' : 'GET', body: data ? JSON.stringify(data) : undefined,
      redirect: 'error', credentials: 'omit', signal: controller.signal,
    });
    if (res.status === 401) throw new Error('Mã đã hết hạn. Kết nối lại bằng cùng tài khoản.');
    return res;
  } finally {
    clearTimeout(timeout);
  }
}

export async function read<T>(auth: Credentials, path: string): Promise<T> {
  const res = await request(auth, path);
  if (!res.ok) throw new Error('Chưa thể tải nội dung. Hãy kiểm tra quyền truy cập.');
  return res.json();
}

// Persist each acknowledgement separately. A crash or a lost response can only
// replay the same idempotent completion for the same assignment and release.
export async function sync(auth: Credentials, pages: Page[], save: (page: Page) => Promise<void>) {
  for (const page of pages) {
    if (page.state !== 'pending') continue;
    const res = await request(auth, 'courses/' + page.course + '/lessons/' + page.lesson + '/complete',
      { revision: page.revision });
    if (res.status === 204) await save({ ...page, state: 'done' });
    else if ([400, 403, 404, 409].includes(res.status)) await save({ ...page, state: 'outdated' });
    else throw new Error('Tiến độ vẫn được lưu trên máy. Hãy đồng bộ lại.');
  }
}
