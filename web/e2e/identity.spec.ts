import { expect, newAdminApi, test } from './helpers.ts';

// Requires the isolated Keycloak realm in deploy/identity and an empty test DB.
test('enterprise login through a real broker', async ({ page, request }) => {
  test.setTimeout(90000);
  test.skip(!process.env.ENTERPRISE_ISSUER, 'requires the Keycloak test realm');
  const api = await newAdminApi(request);
  await api('POST', '/users', { name: 'An Nguyen', email: 'enterprise@example.org', role: 'learner', locale: 'en' });
  await page.goto('/login');
  await page.getByRole('link', { name: 'Continue with organization account' }).click();
  await page.locator('#username').fill('training-user');
  await page.locator('#password').fill('test-identity-login');
  await page.locator('#kc-login').click();
  await expect(page.getByRole('heading', { name: 'My learning' })).toBeVisible();

  // The broker still knows this browser. It only asks again for another account.
  const signOut = async () => {
    await page.getByRole('button', { name: 'Account: An Nguyen' }).click();
    await page.getByRole('button', { name: 'Sign out' }).click();
  };
  await signOut();
  await page.getByRole('link', { name: 'Continue with organization account' }).click();
  await expect(page.getByRole('heading', { name: 'My learning' })).toBeVisible();
  await signOut();
  await page.getByRole('link', { name: 'Use another organization account' }).click();
  await expect(page.locator('#kc-login')).toBeVisible();
});

test('Keycloak verifies a SAML assertion after an LDAP login', async ({ page, request }) => {
  test.skip(!process.env.TEST_FEDERATION, 'requires the local LDAP and SAML fixture');
  test.setTimeout(90000);
  const api = await newAdminApi(request);
  await api('POST', '/users', { name: 'Lan Nguyen', email: 'directory@example.org', role: 'learner', locale: 'en' });
  await page.goto('/login');
  await page.getByRole('link', { name: 'Continue with organization account' }).click();
  await page.getByText('Staff directory').click();
  await page.locator('#username').fill('directory-user');
  await page.locator('#password').fill('test-identity-login');
  await page.locator('#kc-login').click();
  await expect(page.getByRole('button', { name: 'Account: Lan Nguyen' })).toBeVisible({timeout:15000});
});
