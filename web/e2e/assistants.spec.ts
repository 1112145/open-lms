import { createHash, randomUUID } from 'node:crypto';
import type { APIRequestContext, Page } from '@playwright/test';
import { expect, expectToFit, newAdminApi, newCourse, password, signInAsNewAdmin, test } from './helpers.ts';

const verifier = 'a-verifier-that-is-long-enough-for-everyone-1234';
const callback = 'https://claude.ai/api/mcp/auth_callback';

/** The address that Claude opens in the browser. */
function question(redirect = callback, client = 'claude'): string {
  return `/oauth/authorize?${new URLSearchParams({
    response_type: 'code', client_id: client, redirect_uri: redirect, state: 'a b&c', scope: 'lms.read lms.write',
    code_challenge: createHash('sha256').update(verifier).digest('base64url'), code_challenge_method: 'S256', resource: 'http://localhost:8090/mcp',
  })}`;
}

/** Stands in for the site of Claude, and returns what it receives. */
async function answers(page: Page): Promise<URL[]> {
  const got: URL[] = [];
  await page.route('https://claude.ai/**', async (route) => {
    got.push(new URL(route.request().url()));
    await route.fulfill({ contentType: 'text/html', body: '<h1>Back at Claude</h1>' });
  });
  return got;
}

/** Gets the token for the last permission, as Claude does on its own. */
async function finish(request: APIRequestContext, got: URL[]): Promise<string> {
  const form = { grant_type: 'authorization_code', code: got.at(-1)!.searchParams.get('code')!, client_id: 'claude', redirect_uri: callback, code_verifier: verifier };
  const res = await request.post('/oauth/token', { form });
  expect(res.ok()).toBe(true);
  return (await res.json()).access_token;
}

async function newPerson(request: APIRequestContext, role: 'learner' | 'instructor') {
  const api = await newAdminApi(request);
  await api('PUT', '/settings/assistants', { assistants: ['claude', 'chatgpt', 'gemini'], write: true });
  const email = `ai-${randomUUID()}@example.com`;
  const { id } = await api('POST', '/users', { email, name: 'Đỗ An', role, locale: 'en' });
  const { link } = await api<{ link: string }>('POST', `/users/${id}/password-link`);
  return { api, id, email, token: link.split('#')[1]! };
}

async function signIn(page: Page, email: string, secret: string) {
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill(secret);
  await page.getByRole('button', { name: 'Sign in' }).click();
}

test('a learner connects Claude, which then reads their lessons until they disconnect it', async ({ page, request, playwright }) => {
  const { api, id, email, token } = await newPerson(request, 'learner');
  const course = await newCourse(api, `Ladders ${id}`);
  await api('POST', `${course.path}/learners`, { user_ids: [id], group_ids: [], due_at: null });
  const claude = await playwright.request.newContext({ baseURL: 'http://localhost:8090' });
  expect((await claude.post('/api/auth/set-password', { data: { token, password } })).ok()).toBe(true);

  // Claude finds out how to connect.
  const refused = await claude.post('/mcp', { data: {} });
  expect(refused.status()).toBe(401);
  const document = /resource_metadata="([^"]+)"/.exec(refused.headers()['www-authenticate']!)![1]!;
  const { authorization_servers } = await (await claude.get(document)).json();
  const server = await (await claude.get(`${authorization_servers[0]}/.well-known/oauth-authorization-server`)).json();
  expect(server.authorization_endpoint).toBe('http://localhost:8090/oauth/authorize');
  expect(server.token_endpoint).toBe('http://localhost:8090/oauth/token');
  const { client_id } = await (await claude.post(server.registration_endpoint, { data: { client_name: 'Claude', redirect_uris: [callback] } })).json();

  // The person is not signed in yet. The question waits for them.
  const got = await answers(page);
  await page.goto(question(callback, client_id));
  await expect(page.getByRole('heading', { name: 'Connect an AI assistant' })).toBeVisible();
  await signIn(page, email, 'wrong password');
  await expect(page.getByRole('alert')).toBeVisible();
  await signIn(page, email, password);
  await expect(page.getByRole('heading', { name: /^Connect Claude to / })).toBeVisible();
  await expect(page.getByText(email)).toBeVisible();
  await expect(page.getByText('claude.ai', { exact: false })).toBeVisible();
  await expect(page.getByRole('checkbox')).toHaveCount(0);
  await page.getByRole('button', { name: 'Allow', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Back at Claude' })).toBeVisible();
  expect(got[0]!.searchParams.get('state')).toBe('a b&c');
  expect(got[0]!.searchParams.get('iss')).toBe(server.issuer);

  const access = await finish(claude, got);
  const use = (name: string, args: object = {}) =>
    claude.post('/mcp', { headers: { Authorization: `Bearer ${access}` }, data: { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } } });
  const found = JSON.parse((await (await use('search', { query: `ladders ${id}` })).json()).result.content[0].text);
  expect(found.results).toHaveLength(1);
  expect(found.results[0].title).toBe(`Ladders ${id}: Bài 1`);

  // The address leads to the lesson.
  await page.goto(found.results[0].url);
  await expect(page.getByRole('heading', { name: 'Bài 1' })).toBeVisible();
  await page.goto('/');
  await page.getByRole('button', { name: 'Account' }).click();
  await page.getByRole('link', { name: 'AI assistants' }).click();
  await expect(page.getByRole('textbox', { name: 'Address of this site for assistants' })).toHaveValue('http://localhost:8090/mcp');
  await expect(page.getByRole('listitem').filter({ hasText: 'May only read' })).toContainText('Claude');
  page.once('dialog', (dialog) => dialog.accept());
  await page.getByRole('button', { name: 'Disconnect: Claude' }).click();
  await expect(page.getByText('You have not connected an assistant yet.')).toBeVisible();
  expect((await use('list_my_courses')).status()).toBe(401);
  await claude.dispose();
});

test('an instructor decides about changes, and can refuse', async ({ page, request }) => {
  const { email, token } = await newPerson(request, 'instructor');
  expect((await page.request.post('/api/auth/set-password', { data: { token, password } })).ok()).toBe(true);
  expect((await page.request.post('/api/auth/login', { data: { email, password } })).ok()).toBe(true);
  const got = await answers(page);
  await page.goto(question());
  await expect(page.getByRole('listitem').filter({ hasText: 'courses that you can edit' })).toBeVisible();
  await expect(page.getByLabel('Let it make changes too')).toBeChecked();
  await page.getByRole('button', { name: 'Do not allow' }).click();
  await expect(page.getByRole('heading', { name: 'Back at Claude' })).toBeVisible();
  expect(got[0]!.searchParams.get('error')).toBe('access_denied');

  await page.goto(question());
  await page.getByLabel('Let it make changes too').uncheck();
  await page.getByRole('button', { name: 'Allow', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Back at Claude' })).toBeVisible();
  await finish(request, got);
  await page.goto('/assistants');
  await expect(page.getByRole('listitem').filter({ hasText: 'May only read' })).toContainText('Claude');

  // Somebody else at the same computer.
  await page.goto(question());
  await page.getByRole('button', { name: 'Use another account' }).click();
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible();

  // Signing in at Google leads back without the question, which this tab still knows.
  await page.goto('/oauth/authorize?error=sso_unknown');
  await expect(page.getByRole('alert')).toBeVisible();
  await signIn(page, email, password);
  await expect(page.getByRole('heading', { name: /^Connect Claude to / })).toBeVisible();
});

test('unknown apps and assistants that are turned off get no answer', async ({ page, request }) => {
  const { email, token } = await newPerson(request, 'learner');
  expect((await page.request.post('/api/auth/set-password', { data: { token, password } })).ok()).toBe(true);
  expect((await page.request.post('/api/auth/login', { data: { email, password } })).ok()).toBe(true);
  await page.goto('/oauth/authorize');
  await expect(page.getByText('Start connecting in the assistant')).toBeVisible();
  await page.goto(question('https://example.com/callback'));
  await expect(page.getByText('We do not know the app')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Allow' })).toHaveCount(0);
  await page.goto(question('http://localhost:4000/callback', 'computer'));
  await expect(page.getByText('This assistant is turned off here')).toBeVisible();
  await expect(page).toHaveURL(/localhost:8090/);
  await page.getByRole('link', { name: 'How to connect an assistant' }).click();
  await expect(page.getByRole('heading', { name: 'Connect an AI assistant' })).toBeVisible();
});

test('an administrator chooses the assistants and adds an app', async ({ page }) => {
  await signInAsNewAdmin(page, 'Assistants');
  await page.getByRole('link', { name: 'Settings' }).click();
  await page.getByRole('link', { name: 'AI assistants' }).click();
  for (const name of ['Claude', 'ChatGPT', 'Gemini']) await page.getByLabel(name, { exact: true }).check();
  await page.getByLabel('Let assistants make changes').check();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved');
  await expect(page.getByRole('textbox', { name: 'Address of this site for assistants' })).toHaveValue('http://localhost:8090/mcp');

  const name = `Gemini Enterprise ${randomUUID().slice(0, 8)}`;
  await page.getByLabel('Name of the app').fill(name);
  await page.getByLabel('Redirect URI').fill('http://example.com');
  await page.getByRole('button', { name: 'Add app' }).click();
  await expect(page.getByRole('alert')).toContainText('https://');
  await page.getByLabel('Redirect URI').fill('https://vertexaisearch.cloud.google.com/oauth-redirect');
  await page.getByRole('button', { name: 'Add app' }).click();
  await expect(page.getByRole('textbox', { name: 'Client ID' })).toHaveValue(/^app-\d+$/);
  await expect(page.getByRole('textbox', { name: 'Client secret' })).toHaveValue(/^.{30,}$/);
  await expect(page.getByRole('textbox', { name: 'Token URL' })).toHaveValue('http://localhost:8090/oauth/token');
  await page.reload();
  await expect(page.getByRole('textbox', { name: 'Client secret' })).toHaveCount(0);
  await expect(page.getByLabel('Claude', { exact: true })).toBeChecked();
  page.once('dialog', (dialog) => dialog.accept());
  await page.getByRole('button', { name: `Delete: ${name}` }).click();
  await expect(page.getByText(name)).toHaveCount(0);

  await page.getByRole('link', { name: 'Reports' }).click();
  await page.getByRole('link', { name: 'Activity' }).click();
  await expect(page.getByRole('listitem').filter({ hasText: 'Assistants changed the settings for AI assistants: Claude, ChatGPT, Gemini, may make changes' }).first()).toBeVisible();
  await expect(page.getByRole('listitem').filter({ hasText: `Assistants added the app ${name}` })).toBeVisible();
});

test('the guide has the address of the site and the steps for each assistant', async ({ page, request }) => {
  await newPerson(request, 'learner');
  await page.goto('/guide?topic=assistants');
  await page.getByRole('article').getByRole('link', { name: 'AI assistants' }).click();
  await expect(page.getByRole('textbox', { name: 'Address of this site for assistants' })).toHaveValue('http://localhost:8090/mcp');
  const link = new URL((await page.getByRole('link', { name: 'Add to Claude' }).getAttribute('href'))!);
  expect(link.origin + link.pathname).toBe('https://claude.ai/customize/connectors');
  expect(link.searchParams.get('connectorUrl')).toBe('http://localhost:8090/mcp');
  await page.getByRole('link', { name: 'ChatGPT', exact: true }).click();
  await expect(page.getByText('Add custom MCP server').first()).toBeVisible();
  await page.getByRole('link', { name: 'Gemini', exact: true }).click();
  await expect(page.getByText('select “Connect” again')).toBeVisible();
  await page.getByRole('link', { name: 'App on a computer' }).click();
  await expect(page.getByRole('textbox', { name: 'Command' }).first()).toHaveValue('claude mcp add --transport http open-lms http://localhost:8090/mcp');
  await expect(page.getByText('has not turned on this one')).toBeVisible();
  await page.getByRole('button', { name: 'Tiếng Việt' }).click();
  await expect(page.getByRole('heading', { name: 'Kết nối trợ lý AI' })).toBeVisible();
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 360, height: 780 }, isMobile: true, hasTouch: true });

  test('the pages for assistants fit', async ({ page, request }) => {
    const { email, token } = await newPerson(request, 'instructor');
    expect((await page.request.post('/api/auth/set-password', { data: { token, password } })).ok()).toBe(true);
    expect((await page.request.post('/api/auth/login', { data: { email, password } })).ok()).toBe(true);
    await page.goto(question());
    await expect(page.getByRole('button', { name: 'Allow', exact: true })).toBeVisible();
    await expectToFit(page);
    for (const path of ['/assistants', '/guide/ai?for=claude', '/guide/ai?for=chatgpt', '/guide/ai?for=gemini', '/guide/ai?for=computer']) {
      await page.goto(path);
      await expect(page.getByRole('textbox', { name: 'Address of this site for assistants' })).toBeVisible();
      await expectToFit(page);
    }
  });
});
