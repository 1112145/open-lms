import { expect, newAdminApi, signInAsNewAdmin, test } from './helpers.ts';

test('a quiz with every type of question is written, failed and passed', async ({ page }) => {
  const id = Date.now();
  await signInAsNewAdmin(page, `Quiz ${id}`);
  await page.getByRole('link', { name: 'Courses', exact: true }).click();
  await page.getByRole('button', { name: 'New course' }).click();
  await page.getByLabel('Course title').fill(`Quiz ${id}`);
  await page.getByRole('button', { name: 'Create' }).click();
  await page.getByRole('button', { name: 'Add chapter' }).click();
  await page.getByRole('button', { name: 'Add lesson' }).click();
  await page.getByLabel('Lesson title').fill('Final test');
  await page.getByRole('radio', { name: 'Quiz' }).check();
  await page.getByRole('button', { name: 'Create' }).click();

  const dialog = page.getByRole('dialog');
  async function add(type: string, prompt: string, fill: () => Promise<void>) {
    await page.getByRole('button', { name: 'New question' }).click();
    await dialog.getByLabel('Type of question').selectOption(type);
    await dialog.getByLabel('Question', { exact: true }).fill(prompt);
    await fill();
    await dialog.getByRole('button', { name: 'Add', exact: true }).click();
    await expect(dialog).toBeHidden();
  }
  const fill = (label: string, text: string) => dialog.getByLabel(label, { exact: true }).fill(text);
  await add('One correct answer', 'Which is a fruit?', async () => {
    await fill('Answer 1', 'Apple');
    await fill('Answer 2', 'Brick');
    await dialog.getByLabel('Answer 1 is correct').check();
  });
  await add('Several correct answers', 'Which are even?', async () => {
    await fill('Answer 1', 'Two');
    await fill('Answer 2', 'Three');
    await fill('Answer 3', 'Four');
    await dialog.getByLabel('Answer 1 is correct').check();
    await dialog.getByLabel('Answer 3 is correct').check();
  });
  await add('True or false', 'Water is wet', async () => {});
  await add('Fill in the gaps', 'Hà Nội is in ___.', async () => {
    await dialog.getByLabel(/Accepted answers for gap 1/).fill('Vietnam; Việt Nam');
  });
  await add('Match pairs', 'Match them', async () => {
    await fill('Pair 1, left', 'Cat');
    await fill('Pair 1, right', 'Meow');
    await fill('Pair 2, left', 'Dog');
    await fill('Pair 2, right', 'Woof');
  });
  await add('Put in order', 'Order them', async () => {
    await fill('Item 1', 'First');
    await fill('Item 2', 'Second');
  });
  await page.getByLabel('Score needed to pass').fill('100');
  await page.getByLabel('Time limit in minutes').fill('30');
  await page.getByLabel('Show the correct answers').check();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved');
  await page.getByRole('link', { name: 'Back to the course' }).click();
  await page.getByRole('button', { name: 'Publish' }).click();
  await page.getByRole('link', { name: 'Learners' }).click();
  await page.getByRole('button', { name: 'Assign' }).click();
  await dialog.getByLabel('People or groups').fill(`quiz ${id}`);
  await dialog.getByRole('button', { name: `Quiz ${id}` }).click();
  await dialog.getByRole('button', { name: 'Assign', exact: true }).click();
  await expect(page.getByText('0 of 1 lessons')).toBeVisible();

  // The first attempt is submitted without any answers.
  await page.getByRole('link', { name: 'My learning' }).click();
  await page.getByRole('link', { name: 'Start' }).click();
  await page.getByRole('button', { name: 'Start the quiz' }).click();
  await expect(page.getByRole('timer')).toContainText('Time left: 29:');
  const submit = page.getByRole('button', { name: 'Submit answers' });
  page.once('dialog', (d) => d.accept());
  await submit.click();
  await expect(page.getByRole('status')).toHaveText('Not passed, 0%');
  await expect(page.getByText('Correct answer: Two; Four')).toBeVisible();

  await page.getByRole('button', { name: 'Try again' }).click();
  await page.getByLabel('Apple').check();
  await page.getByLabel('Two').check();
  await page.getByLabel('Four').check();
  await page.getByLabel('True').check();
  await page.getByLabel('Gap 1').fill('việt nam');
  await expect(page.getByText('Answers saved')).toBeVisible();
  // A reload loses nothing.
  await page.reload();
  await expect(page.getByLabel('Apple')).toBeChecked();
  await expect(page.getByLabel('Gap 1')).toHaveValue('việt nam');
  await page.getByLabel('Cat').selectOption('Meow');
  await page.getByLabel('Dog').selectOption('Woof');
  await page.getByRole('button', { name: 'Move up: First' }).click();
  await submit.click();
  await expect(page.getByText('Passed with 100%').first()).toBeVisible();
  await expect(page.getByText('You have completed this course.')).toBeVisible();
});

test('questions are imported from a file after a look at its mistakes', async ({ page }) => {
  const api = await newAdminApi(page.request);
  const course = await api('POST', '/courses', { title: `Import ${Date.now()}` });
  const path = `/courses/${course.id}`;
  const { chapters } = await api<{ chapters: { id: number }[] }>('PUT', `${path}/outline`, { chapters: [{ id: null, title: 'Chapter 1', lessons: [] }] });
  const lesson = await api('POST', `${path}/lessons`, { chapter_id: chapters[0]!.id, title: 'Final test', kind: 'quiz' });
  await page.goto(`${path}/lessons/${lesson.id}`);

  const dialog = page.getByRole('dialog');
  const choose = (text: string) =>
    dialog.locator('input[type=file]').setInputFiles({ name: 'questions.txt', mimeType: 'text/plain', buffer: Buffer.from(text) });
  await page.getByRole('button', { name: 'Import from a file' }).click();
  await choose('Only a note.');
  await expect(dialog.getByRole('alert')).toContainText('No questions were found.');
  const file = 'Which one floats?{=Wood ~Iron}\n\nDescribe your work.{}\n\nThe sun is {=hot =warm} today.';
  await choose(file);
  await expect(dialog.getByRole('alert')).toHaveText('Questions with a mistake, which will be left out: 1');
  await expect(dialog).toContainText('Line 3: Describe your work.');
  await expect(dialog).toContainText('Wood (correct answer)');
  await dialog.getByRole('button', { name: 'Add 2 to the quiz' }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText('The sun is ___ today.')).toBeVisible();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Saved')).toBeVisible();

  // The corrected file brings only what is missing.
  await page.getByRole('button', { name: 'Import from a file' }).click();
  await choose(file.replace('{}', '{T}'));
  await expect(dialog).toContainText('Already in this quiz: 2');
  await dialog.getByRole('button', { name: 'Add 1 to the quiz' }).click();
  await expect(page.getByRole('main').getByRole('listitem')).toHaveCount(3);
});
