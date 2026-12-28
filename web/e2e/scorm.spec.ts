import { expect, newAdminApi, test } from './helpers.ts';

// Set SCORM_SAMPLES to a folder containing Rustici's two RuntimeBasicCalls ZIPs
// to repeat these checks with real third-party packages.
for (const edition of ['1.2', '2004']) {
  test('launch, resume and complete SCORM ' + edition, async ({ page }) => {
    const legacy = edition === '1.2';
    const api = await newAdminApi(page.request);
    const me = await api('GET', '/me');
    const { id } = await api('POST', '/courses', { title: 'Safety ' + edition });
    const path = '/courses/' + id;
    const { chapters } = await api<{ chapters: { id: number }[] }>('PUT', path + '/outline', {
      chapters: [{ id: null, title: 'Test', lessons: [] }],
    });
    const lesson = await api('POST', path + '/lessons', { chapter_id: chapters[0]!.id, title: 'Training', kind: 'scorm' });
    await page.goto(path + '/lessons/' + lesson.id);
    const samples = process.env.SCORM_SAMPLES;
    const file = samples ? samples + '/RuntimeBasicCalls_SCORM' + (legacy ? '12' : '20043rdEdition') + '.zip' : 'e2e/scorm-' + edition + '.zip';
    await page.getByLabel('Upload a SCORM package').setInputFiles(file);
    await expect(page.getByText(/\.zip$/)).toBeVisible();
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Saved')).toBeVisible();
    await api('POST', path + '/publish');
    await api('POST', path + '/learners', { user_ids: [me.id], group_ids: [] });
    await page.goto('/learn/' + id);
    const player = page.frameLocator('iframe[title=Training]');
    const content = player.frameLocator('iframe');
    const ready = samples ? content.locator('#butNext') : content.getByText('Safety');
    if (samples) page.on('dialog', (dialog) => void dialog.accept());
    await expect(ready).toBeVisible();
    await expect(page.getByRole('button', { name: 'Complete lesson' })).toHaveCount(0);
    expect(await player.locator('body').evaluate(() => location.hostname)).toBe('127.0.0.1');
    // Exercise the same runtime API a SCO calls, including the synchronous commit response.
    const call = (fn: string, ...args: string[]) => player.locator('body').evaluate((_, [method, ...params]) => {
      const host = window as unknown as Record<string, Record<string, (...args: string[]) => string>>;
      return (host.API ?? host.API_1484_11)![method!]!(...params);
    }, [legacy ? 'LMS' + fn : fn, ...args]);
    expect(await call('SetValue', 'cmi.suspend_data', 'page 2')).toBe('true');
    expect(await call('Commit', '')).toBe('true');
    await page.reload();
    await expect(ready).toBeVisible();
    expect(await call('GetValue', 'cmi.suspend_data')).toBe('page 2');
    expect(await call('SetValue', legacy ? 'cmi.core.lesson_status' : 'cmi.completion_status', 'completed')).toBe('true');
    expect(await call('Commit', '')).toBe('true');
    await expect(page.getByText('You have completed this course.')).toBeVisible();
  });
}
