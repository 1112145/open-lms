import test from 'node:test';
import assert from 'node:assert/strict';
import { credentials, sync, type Page } from './sync.ts';

test('only an HTTPS origin and a reader token are accepted', () => {
  for (const url of ['http://school', 'https://host@school', 'https://school/redirect']) {
    assert.throws(() => credentials(url, 'a'.repeat(43)));
  }
});

test('persist each acknowledgement, keep unsent work through reconnect and stop on revocation', async t => {
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });
  const auth = credentials('https://school/', 'a'.repeat(43));
  const pages: Page[] = [1, 2, 3, 4].map(lesson => ({
    course: 18, lesson, revision: 'release', title: 'lesson', text: 'text', state: 'pending',
  }));
  const calls: number[] = [];
  const replies = [204, 0, 409, 401, 204, 204];
  globalThis.fetch = async (url, options) => {
    calls.push(Number(String(url).split('/').at(-2)));
    assert.deepEqual(JSON.parse(String(options?.body)), { revision: 'release' });
    const status = replies.shift();
    if (!status) throw new Error('offline');
    return new Response(null, { status });
  };
  const run = () => sync(auth, pages, async p => { pages[p.lesson - 1] = p; });
  await assert.rejects(run, /offline/);
  await assert.rejects(run, /hết hạn/);
  await run();
  assert.deepEqual(calls, [1, 2, 2, 3, 3, 4]);
  assert.deepEqual(pages.map(p => p.state), ['done','outdated','done','done']);
});

test('a server error and a failed local acknowledgement both preserve the original revision', async t => {
  const auth = credentials('https://school', 'b'.repeat(43));
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });
  let cached: Page = {
    course: 1, lesson: 2, title: 'Lesson', text: 'Body', revision: 'enrollment/release', state: 'pending',
  };
  const calls: string[] = [];
  globalThis.fetch = async (url, options) => {
    assert.equal(url, 'https://school/api/mobile/courses/1/lessons/2/complete');
    assert.equal(options?.method, 'POST');
    calls.push(JSON.parse(String(options?.body)).revision);
    return new Response(null, { status: calls.length === 1 ? 503 : 204 });
  };
  let failWrite = true;
  const run = () => sync(auth, [cached], async page => {
    if (failWrite) throw new Error('failed to persist');
    cached = page;
  });
  await assert.rejects(run, /đồng bộ lại/);
  assert.equal(cached.state, 'pending');
  await assert.rejects(run, /failed to persist/);
  assert.equal(cached.state, 'pending');
  failWrite = false;
  await run();
  assert.equal(cached.state, 'done');
  await run();
  assert.deepEqual(calls, Array(3).fill('enrollment/release'));
});
