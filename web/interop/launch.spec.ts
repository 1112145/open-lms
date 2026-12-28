import { expect, expectToFit, newAdminApi, test } from '../e2e/helpers.ts';
import type { Page } from '@playwright/test';

async function assign(page: Page, kind: 'cmi5' | 'lti', url = '') {
  const api = await newAdminApi(page.request);
  const me = await api('GET', '/me');
  const { id } = await api('POST', '/courses', { title: 'Interoperability ' + kind });
  const path = '/courses/' + id;
  const { chapters } = await api<{ chapters: { id: number }[] }>('PUT', path + '/outline', {
    chapters: [{ id: null, title: 'Standards', lessons: [] }],
  });
  const title = 'Training';
  const lesson = await api('POST', path + '/lessons', { chapter_id: chapters[0]!.id, title, kind });
  if (url) {
    await api('PUT', path + '/lessons/' + lesson.id, { title, body: '', url, file_id: null, must_play: false });
  }
  await api('POST', path + '/publish');
  await api('POST', path + '/learners', { user_ids: [me.id], group_ids: [] });
  await page.goto('/learn/' + id);
  return { id, lesson: lesson.id };
}

test('ADL 004-1 completes a cmi5 lesson with a real LRS', async ({ page }) => {
  const course = process.env.TEST_CMI5_COURSE;
  if (!course) throw new Error('Set TEST_CMI5_COURSE to the CATAPULT ID of ADL 004-1');
  await page.setViewportSize({ width: 375, height: 720 });
  const { id, lesson } = await assign(page, 'cmi5', course);
  const link = page.getByRole('link', { name: /Launch in a new tab.*004-1/ });
  await expect(link).toBeVisible();
  await expectToFit(page);
  const opened = page.context().waitForEvent('page');
  await link.click();
  const player = await opened;
  await expect(player.locator('#result')).toContainText(/"success"\s*:\s*true/, { timeout: 45000 });
  await player.close();
  await page.bringToFront();
  const done = page.getByText('You have completed this course.');
  // Headless browsers may keep the tab focused during a popup.
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(done).toBeVisible();
  const replay = await page.request.post('/api/my/courses/' + id + '/lessons/' + lesson + '/cmi5');
  expect(await replay.json()).toEqual({ completed: true });
  await page.reload();
  await expect(done).toBeVisible();

  const activity = 'https://localhost:10090/learn/' + id;
  const auth = Buffer.from(process.env.TEST_XAPI_USER + ':' + process.env.TEST_XAPI_PASSWORD).toString('base64');
  await expect.poll(async () => {
    const batch = await page.request.get('https://127.0.0.1:5399/xapi/statements', {
      params: { activity }, maxRedirects: 0,
      headers: { Authorization: 'Basic ' + auth, 'X-Experience-API-Version': '1.0.3' },
    });
    expect(batch.ok()).toBeTruthy();
    return (await batch.json()).statements;
  }, { timeout: 45000 }).toEqual([
    expect.objectContaining({
      verb: expect.objectContaining({ id: 'http://adlnet.gov/expapi/verbs/completed' }),
      object: expect.objectContaining({ id: activity }),
    }),
  ]);
});

test('PyLTI1p3 validates the resource link launch', async ({ page }) => {
  const { lesson } = await assign(page, 'lti');
  const opened = page.context().waitForEvent('page');
  await page.getByRole('link', { name: 'Launch in a new tab' }).click();
  const tool = await opened;
  await tool.waitForURL('https://127.0.0.1:5397/launch');
  expect(JSON.parse(await tool.locator('body').innerText())).toEqual({
    resource: { id: String(lesson), title: 'Training' },
    roles: ['http://purl.imsglobal.org/vocab/lis/v2/membership#Learner'],
    deployment: 'one', version: '1.3.0',
  });
});
