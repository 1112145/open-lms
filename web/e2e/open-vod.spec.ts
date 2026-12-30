import { createHmac } from 'node:crypto';
import { expect, newAdminApi, test } from './helpers.ts';

// Stands in for the player of Open VOD. It shows its token, and a click asks the page for a new one.
const player = `<!doctype html><p id="token"></p><button>Renew</button><script>
  const show = (token) => (document.getElementById('token').textContent = token);
  show(new URLSearchParams(location.search).get('token'));
  addEventListener('message', ({ data }) => {
    const message = JSON.parse(data);
    if (message.context === 'open-vod' && message.type === 'token' && message.id === 'r1') show(message.token + ' again');
  });
  document.querySelector('button').onclick = () =>
    parent.postMessage(JSON.stringify({ context: 'open-vod', type: 'token-request', id: 'r1' }), '*');
</script>`;

function claims(token: string) {
  const [header, payload, signature] = token.split('.') as [string, string, string];
  const right = createHmac('sha256', 'only-for-the-browser-tests-0123456789').update(`${header}.${payload}`).digest('base64url');
  expect(signature).toBe(right);
  return JSON.parse(Buffer.from(payload, 'base64url').toString());
}

test('a video of Open VOD is embedded and plays with tokens for the learner', async ({ page }) => {
  await page.route('https://player.example.com/**', (route) => route.fulfill({ contentType: 'text/html', body: player }));
  const api = await newAdminApi(page.request);
  const me = await api<{ id: number; email: string }>('GET', '/me');
  const course = await api('POST', '/courses', { title: `Fire drill ${Date.now()}` });
  const path = `/courses/${course.id}`;
  const { chapters } = await api<{ chapters: { id: number }[] }>('PUT', `${path}/outline`, {
    chapters: [{ id: null, title: 'Chapter 1', lessons: [] }],
  });
  const lesson = await api('POST', `${path}/lessons`, { chapter_id: chapters[0]!.id, title: 'Watch this', kind: 'embed' });

  await page.goto(`${path}/lessons/${lesson.id}`);
  const address = page.getByLabel('Page address or embed code');
  await address.fill('<iframe src="https://other.example.com/embed/default/v1?token={token}" allowfullscreen></iframe>');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('alert')).toContainText('not connected to the Open VOD');
  await address.fill('<iframe src="https://player.example.com/embed/default/v1?token={token}" allowfullscreen height="600px"></iframe>');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(address).toHaveValue('https://player.example.com/embed/default/v1');
  const frame = page.frameLocator('iframe[title="Watch this"]');
  await expect(frame.locator('#token')).toContainText('.');

  await api('POST', `${path}/publish`);
  await api('POST', `${path}/learners`, { user_ids: [me.id], group_ids: [], due_at: null });
  await page.goto(`/learn/${course.id}`);
  const first = await frame.locator('#token').textContent();
  expect(claims(first!)).toMatchObject({ vid: 'v1', sub: String(me.id), wm: me.email });
  // A copy of the address would work for whoever gets it.
  await expect(page.getByRole('link', { name: 'Open in a new tab' })).toBeHidden();

  await frame.getByRole('button', { name: 'Renew' }).click();
  await expect(frame.locator('#token')).toContainText(' again');
  expect(claims((await frame.locator('#token').textContent())!.replace(' again', ''))).toMatchObject({ vid: 'v1' });
});
