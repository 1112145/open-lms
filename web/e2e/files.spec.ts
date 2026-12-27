import { type Api, expect, newAdminApi, pdf, test } from './helpers.ts';

/** Creates a lesson for a file and returns its page. */
async function newFileLesson(api: Api): Promise<string> {
  const course = await api('POST', '/courses', { title: 'Files' });
  const { chapters } = await api<{ chapters: { id: number }[] }>('PUT', `/courses/${course.id}/outline`, {
    chapters: [{ id: null, title: 'Chapter', lessons: [] }],
  });
  const lesson = await api('POST', `/courses/${course.id}/lessons`, { chapter_id: chapters[0]!.id, title: 'Document', kind: 'file' });
  return `/courses/${course.id}/lessons/${lesson.id}`;
}

test('an upload goes on in smaller parts after one is refused', async ({ page }) => {
  // The proxy in front of the server does not accept the second part, which is larger than the first.
  const parts: string[] = [];
  await page.route('**/content?offset=*', (route) => {
    parts.push(new URL(route.request().url()).search);
    return parts.length === 2 ? route.fulfill({ status: 413 }) : route.continue();
  });
  const file = pdf(1_000_000);
  await page.goto(await newFileLesson(await newAdminApi(page.request)));
  await page.getByLabel('Choose a file').setInputFiles({ name: 'big.pdf', mimeType: 'application/pdf', buffer: file });
  const link = page.getByRole('link', { name: 'big.pdf' });
  await expect(link).toBeVisible();
  expect(parts).toEqual(['?offset=0', '?offset=262144', '?offset=262144', '?offset=524288', '?offset=786432']);
  const stored = await page.request.get((await link.getAttribute('href'))!);
  expect(file.equals(await stored.body())).toBe(true);
});

test('a Word file is shown on the page as soon as there is a PDF of it', async ({ page }) => {
  await page.goto(await newFileLesson(await newAdminApi(page.request)));
  await page.getByLabel('Choose a file').setInputFiles({ name: 'Rules.docx', mimeType: '', buffer: Buffer.from('x') });
  await expect(page.getByRole('status')).toHaveText(/being prepared/);
  const original = page.getByRole('link', { name: 'Download: Rules.docx' });
  await expect(original).toHaveAttribute('href', /^\/api\/files\/[^/]+$/);

  // No converter runs during these tests, so this does its part.
  await page.route('**/api/files/*/pdf', (route) => route.fulfill({ contentType: 'application/pdf', body: pdf() }));
  await page.route('**/api/files/*/info', async (route) => {
    const response = await route.fetch();
    const file = await response.json();
    expect(file.view).toBe('waiting');
    await route.fulfill({ response, json: { ...file, view: 'pdf' } });
  });
  await expect(page.getByTitle('Rules.docx')).toHaveAttribute('src', /\/pdf$/);
  await expect(page.getByRole('link', { name: 'Open in a new tab' })).toHaveAttribute('href', /\/pdf$/);
  await expect(original).toBeVisible();
  await expect(page.getByRole('status')).toBeHidden();
});
