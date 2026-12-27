import { expect, newAdminApi, newCourse, signInAsNewAdmin, test } from './helpers.ts';

test('people are imported, and show up in reports and activity', async ({ page }) => {
  const id = Date.now();
  await signInAsNewAdmin(page, `Admin ${id}`);
  await page.getByRole('link', { name: 'Users' }).click();
  await page.getByRole('button', { name: 'Import' }).click();
  const dialog = page.getByRole('dialog');
  const send = (rows: string) =>
    dialog.locator('input[type=file]').setInputFiles({
      name: 'people.csv',
      mimeType: 'text/csv',
      buffer: Buffer.from(`Họ tên;Email;Nhóm;Quản lý\n${rows}`),
    });
  await send(`Đỗ An;not an address;;`);
  await expect(dialog.getByRole('listitem')).toHaveText('Row 2: This is not an email address (not an address)');
  await send(`Đỗ An ${id};an-${id}@example.com;Kho ${id};\nBình;binh-${id}@example.com;;an-${id}@example.com`);
  await expect(dialog.getByRole('status')).toHaveText('New people: 2');
  await dialog.getByRole('button', { name: 'Add and send invitations' }).click();
  await expect(dialog.getByRole('status')).toContainText('Added 2 people');
  await dialog.getByRole('button', { name: 'Close' }).click();
  await page.getByLabel('Search').fill(`do an ${id}`);
  await expect(page.getByRole('button', { name: `Edit: Đỗ An ${id}` })).toBeVisible();

  await page.getByRole('link', { name: 'Reports' }).click();
  const download = page.waitForEvent('download');
  await page.getByRole('link', { name: 'Export to Excel' }).click();
  expect((await download).suggestedFilename()).toMatch(/^progress-.*\.xlsx$/);
  await page.getByRole('link', { name: 'Activity' }).click();
  await expect(page.getByRole('listitem').filter({ hasText: `Admin ${id} imported 2 users: Đỗ An ${id}, Bình` })).toBeVisible();
});

test('the name, color and domain are changed', async ({ page }) => {
  await signInAsNewAdmin(page, 'Brand');
  await page.getByRole('link', { name: 'Settings' }).click();
  await page.getByLabel('Color of buttons and links').fill('#ffee00');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('alert')).toContainText('hard to read');
  await page.getByLabel('Color of buttons and links').fill('#1d4ed8');
  await page.getByLabel('Name', { exact: true }).fill('Acme Academy');
  await page.getByLabel('Your own domain').fill('not a domain');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('alert')).toContainText('not a domain');
  // Other tests use the links as well, so this has to be the address they already have.
  await page.getByLabel('Your own domain').fill('http://LOCALHOST:8090/users');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved');
  await expect(page.getByLabel('Your own domain')).toHaveValue('localhost:8090');
  await expect(page.getByRole('button', { name: 'Save' })).toHaveCSS('background-color', 'rgb(29, 78, 216)');
  await page.getByRole('button', { name: 'Account' }).click();
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page).toHaveTitle('Sign in · Acme Academy');
});

test('reminders are changed', async ({ page }) => {
  await signInAsNewAdmin(page, 'Reminders');
  await page.getByRole('link', { name: 'Settings' }).click();
  await page.getByRole('link', { name: 'Reminders' }).click();
  await expect(page.getByLabel('7 days before', { exact: true })).toBeChecked();
  await page.getByLabel('3 days before', { exact: true }).check();
  await page.getByLabel('1 day before').uncheck();
  await page.getByLabel('Email learners and their managers').selectOption('Every day');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved');
  await page.reload();
  await expect(page.getByLabel('3 days before', { exact: true })).toBeChecked();
  await expect(page.getByLabel('1 day before')).not.toBeChecked();
  await expect(page.getByLabel('Email learners and their managers')).toHaveValue('1');
});

test('people of a company can ask for an account', async ({ page, browser }) => {
  await signInAsNewAdmin(page, 'Quản trị viên');
  await page.goto('/settings/sign-up');
  await page.getByLabel('People can create an account themselves').check();
  await page.getByLabel('Allowed email domains').fill('company.example, @branch.example');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved');
  await page.reload();
  await expect(page.getByLabel('Allowed email domains')).toHaveValue('company.example, branch.example');
  await expect(page.getByLabel('An administrator approves each new account')).toBeChecked();

  const visitor = await browser.newPage();
  await visitor.goto('/login');
  await visitor.getByRole('link', { name: 'Create an account' }).click();
  await visitor.getByLabel('Full name').fill('Trần Mai');
  await visitor.getByLabel('Email').fill('mai@other.example');
  await visitor.getByRole('button', { name: 'Continue' }).click();
  await expect(visitor.getByRole('alert')).toContainText('cannot be used');
  await visitor.getByLabel('Email').fill('mai@branch.example');
  await visitor.getByRole('button', { name: 'Continue' }).click();
  await expect(visitor.getByRole('status')).toContainText('mai@branch.example');

  await page.getByLabel('People can create an account themselves').uncheck();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved');
  await visitor.goto('/sign-up');
  await expect(visitor.getByText('Only an administrator can create accounts')).toBeVisible();
  await visitor.close();
});

test('a rule assigns a course to people who join a group', async ({ page }) => {
  const id = Date.now();
  const api = await newAdminApi(page.request);
  const me = await api('GET', '/me');
  const [group, course] = [`Drivers ${id}`, `Road safety ${id}`];
  const { id: groupId } = await api('POST', '/groups', { name: group });
  await newCourse(api, course);

  await page.goto('/settings');
  await page.getByRole('link', { name: 'Automation' }).click();
  await page.getByRole('button', { name: 'New rule' }).click();
  await page.getByLabel('Group', { exact: true }).fill(group);
  await page.getByRole('button', { name: group }).click();
  await page.getByLabel('Course', { exact: true }).fill(course);
  await page.getByRole('button', { name: course }).click();
  await page.getByRole('button', { name: 'Create' }).click();
  const rule = `When someone joins the group ${group}, assign the course ${course}`;
  await expect(page.getByRole('listitem').filter({ hasText: rule })).toBeVisible();

  await api('POST', `/groups/${groupId}/members`, { user_ids: [me.id] });
  await page.goto('/');
  await expect(page.getByRole('heading', { name: course })).toBeVisible();
  await page.goto('/reports?tab=activity');
  await expect(page.getByText(`The system followed a rule and assigned the course ${course} to Admin`)).toBeVisible();
  await expect(page.getByText(`Admin added a rule: ${rule}`)).toBeVisible();
});
