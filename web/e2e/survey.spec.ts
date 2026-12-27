import { expect, newAdminApi, test } from './helpers.ts';

test('a survey is written, answered and evaluated', async ({ page }) => {
  const api = await newAdminApi(page.request);
  const me = await api('GET', '/me');
  const course = await api('POST', '/courses', { title: `Customer service ${Date.now()}` });
  const path = `/courses/${course.id}`;
  await api('PUT', `${path}/outline`, { chapters: [{ id: null, title: 'Chapter 1', lessons: [] }] });

  await page.goto(path);
  await page.getByRole('button', { name: 'Add lesson' }).click();
  await page.getByLabel('Lesson title').fill('Your opinion');
  await page.getByLabel('Survey').check();
  await page.getByRole('button', { name: 'Create' }).click();
  await page.getByRole('button', { name: 'Use common questions' }).click();
  await page.getByRole('button', { name: 'New question' }).click();
  await page.getByLabel('Question', { exact: true }).last().fill('What helped you?');
  await page.getByLabel('Type of question').last().selectOption('Several choices');
  await page.getByLabel('Choices, one on each line').fill('Videos\nQuiz\n\nTexts');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Saved')).toBeVisible();
  await expect(page.getByLabel('Choices, one on each line')).toHaveValue('Videos\nQuiz\nTexts');
  await page.getByRole('link', { name: 'Back to the course' }).click();
  await page.getByRole('button', { name: 'Publish' }).click();
  await expect(page.getByText('Published', { exact: true })).toBeVisible();
  await api('POST', `${path}/learners`, { user_ids: [me.id], group_ids: [], due_at: null });

  await page.goto(`/learn/${course.id}`);
  await expect(page.getByRole('main')).toContainText('Your answers are stored without your name.');
  await page.getByRole('group', { name: 'How useful' }).getByText('4', { exact: true }).click();
  await page.getByRole('group', { name: 'How easy' }).getByText('5', { exact: true }).click();
  await page.getByRole('button', { name: 'Send answers' }).click();
  // The last question still needs an answer.
  await expect(page.getByLabel('Videos')).toBeFocused();
  await page.getByLabel('Quiz').check();
  await page.getByLabel('Texts').check();
  await page.getByRole('textbox').fill('More examples');
  await page.getByRole('button', { name: 'Send answers' }).click();
  await expect(page.getByText('You have completed this course.')).toBeVisible();
  await expect(page.getByText('Thank you.')).toBeVisible();

  await page.goto(path);
  await page.getByRole('link', { name: 'Survey results' }).click();
  await expect(page.getByRole('listitem').filter({ hasText: 'How useful' })).toContainText('4.0 / 5');
  await expect(page.getByRole('main')).toContainText('More examples');
  const file = await page.request.get((await page.getByRole('link', { name: 'Export to CSV' }).getAttribute('href'))!);
  expect(await file.text()).toContain('4,5,More examples,Quiz; Texts');
});
