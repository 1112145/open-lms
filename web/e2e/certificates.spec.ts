import { expect, newAdminApi, newCourse, test } from './helpers.ts';

test('a certificate is designed, earned and checked by a visitor', async ({ page, browser }) => {
  const id = Date.now();
  const api = await newAdminApi(page.request);
  const course = await newCourse(api, `Fire safety ${id}`);
  const me = await api('GET', '/me');
  await api('POST', `${course.path}/learners`, { user_ids: [me.id], group_ids: [], due_at: null });

  await page.goto('/settings/certificates');
  await page.getByRole('button', { name: 'New template' }).click();
  await page.getByLabel('Name of the template').fill(`Safety ${id}`);
  await page.getByRole('button', { name: 'Create', exact: true }).click();
  const heading = page.getByRole('button', { name: 'CERTIFICATE OF COMPLETION' });
  const { x, y, width } = (await heading.boundingBox())!;
  await page.mouse.move(x + width / 2, y + 5);
  await page.mouse.down();
  await page.mouse.move(x + width / 2 - 40, y + 45, { steps: 3 });
  await page.mouse.up();
  await expect(page.getByLabel('Left', { exact: true })).not.toHaveValue('30');
  await page.getByLabel('Text', { exact: true }).fill('Đã hoàn thành xuất sắc');
  await page.getByRole('button', { name: 'Save' }).click();
  const sample = await page.request.get((await page.getByRole('link', { name: 'Open a sample (PDF)' }).getAttribute('href'))!);
  expect((await sample.body()).subarray(0, 5).toString()).toBe('%PDF-');

  await page.goto(`${course.path}`);
  await page.getByRole('link', { name: 'Details' }).click();
  await page.getByLabel('Certificate').selectOption(`Safety ${id}`);
  await page.getByLabel('Valid for (months)').fill('12');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByRole('button', { name: 'Publish changes' }).click();
  await expect(page.getByText('Published', { exact: true })).toBeVisible();

  await page.goto(`/learn/${course.id}`);
  await page.getByRole('button', { name: 'Complete' }).click();
  const link = page.getByRole('link', { name: 'Certificate' });
  const code = (await link.getAttribute('href'))!.split('/').at(-2)!;
  await page.getByRole('button', { name: 'Account' }).click();
  await page.getByRole('link', { name: 'My certificates' }).click();
  await expect(page.getByText('Valid until')).toBeVisible();

  const visitor = await browser.newPage();
  await visitor.goto('/verify');
  await visitor.getByLabel('Code on the certificate').fill('0000 0000 0000');
  await visitor.getByRole('button', { name: 'Check' }).click();
  await expect(visitor.getByRole('alert')).toContainText('No certificate has this code');
  await visitor.getByLabel('Code on the certificate').fill(code.replaceAll('-', '').toLowerCase());
  await visitor.getByRole('button', { name: 'Check' }).click();
  await expect(visitor.getByText('This certificate is valid')).toBeVisible();
  await expect(visitor.getByText(`Fire safety ${id}`)).toBeVisible();
  await visitor.close();
});
