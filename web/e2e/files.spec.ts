import { expect, newAdminApi, pdf, test } from './helpers.ts';

test('an upload goes on in smaller parts after one is refused', async ({ page }) => {
  const api = await newAdminApi(page.request);
  const course = await api('POST', '/courses', { title: 'Upload' });
  const { chapters } = await api<{ chapters: { id: number }[] }>('PUT', `/courses/${course.id}/outline`, {
    chapters: [{ id: null, title: 'Chapter', lessons: [] }],
  });
  const lesson = await api('POST', `/courses/${course.id}/lessons`, { chapter_id: chapters[0]!.id, title: 'Document', kind: 'file' });

  // The proxy in front of the server does not accept the second part, which is larger than the first.
  const parts: string[] = [];
  await page.route('**/content?offset=*', (route) => {
    parts.push(new URL(route.request().url()).search);
    return parts.length === 2 ? route.fulfill({ status: 413 }) : route.continue();
  });
  const file = pdf(1_000_000);
  await page.goto(`/courses/${course.id}/lessons/${lesson.id}`);
  await page.getByLabel('Choose a file').setInputFiles({ name: 'big.pdf', mimeType: 'application/pdf', buffer: file });
  const link = page.getByRole('link', { name: 'big.pdf' });
  await expect(link).toBeVisible();
  expect(parts).toEqual(['?offset=0', '?offset=262144', '?offset=262144', '?offset=524288', '?offset=786432']);
  const stored = await page.request.get((await link.getAttribute('href'))!);
  expect(file.equals(await stored.body())).toBe(true);
});
