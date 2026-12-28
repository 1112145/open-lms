import { readFileSync } from 'node:fs';
import { expect, newAdminApi, test } from './helpers.ts';

test('a video is watched in the version for the connection, with subtitles', async ({ page }) => {
  const api = await newAdminApi(page.request);
  const me = await api('GET', '/me');
  const course = await api('POST', '/courses', { title: `Forklifts ${Date.now()}` });
  const path = `/courses/${course.id}`;
  const { chapters } = await api<{ chapters: { id: number }[] }>('PUT', `${path}/outline`, {
    chapters: [{ id: null, title: 'Chapter 1', lessons: [] }],
  });
  const lesson = await api('POST', `${path}/lessons`, { chapter_id: chapters[0]!.id, title: 'Watch this', kind: 'file' });

  await page.goto(`${path}/lessons/${lesson.id}`);
  await page.getByLabel('Choose a file').setInputFiles('e2e/clip.mp4');
  await expect(page.getByText('Versions for slow connections are being made.')).toBeVisible();
  await page.getByLabel('Learners must play it to the end').check();
  const add = page.getByLabel('Add a file with subtitles');
  await add.setInputFiles({ name: 'notes.srt', mimeType: '', buffer: Buffer.from('No times here') });
  await expect(page.getByRole('alert')).toContainText('This is not an SRT or WebVTT file');
  const srt = (text: string) => Buffer.from(`1\r\n00:00:00,000 --> 00:00:01,000\r\n${text}\r\n`);
  await add.setInputFiles({ name: 'clip.vi.srt', mimeType: '', buffer: srt('Đội mũ bảo hộ') });
  await expect(page.getByLabel('Language of clip.vi.srt')).toHaveValue('vi');
  await add.setInputFiles({ name: 'clip.srt', mimeType: '', buffer: srt('Wear a helmet') });
  await expect(page.getByLabel('Language of clip.srt')).toHaveValue('en');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Saved')).toBeVisible();
  await api('POST', `${path}/publish`);
  await api('POST', `${path}/learners`, { user_ids: [me.id], group_ids: [], due_at: null });

  // No converter runs during these tests, so this does its part.
  await page.route(`**/api/my/courses/*/lessons/${lesson.id}`, async (route) => {
    const response = await route.fetch();
    const lesson = await response.json();
    expect(lesson.file.view).toBe('waiting');
    await route.fulfill({ response, json: { ...lesson, file: { ...lesson.file, view: 'hls' } } });
  });
  const loaded: string[] = [];
  await page.route('**/api/files/*/hls/*', async (route) => {
    const name = route.request().url().split('/').at(-1)!;
    loaded.push(name);
    const body = readFileSync(`e2e/versions/${name}`);
    const [start, end] = route.request().headers().range?.match(/\d+/g)?.map(Number) ?? [];
    if (start === undefined || end === undefined) return route.fulfill({ body });
    await route.fulfill({
      status: 206,
      headers: { 'Content-Range': `bytes ${start}-${end}/${body.length}` },
      body: body.subarray(start, end + 1),
    });
  });
  await page.goto(`/learn/${course.id}`);
  const next = page.getByRole('button', { name: 'Complete lesson' });
  await expect(next).toBeDisabled();
  const video = page.locator('video');
  const play = () =>
    video.evaluate(async (video: HTMLVideoElement) => {
      video.muted = true;
      await video.play();
      const [track] = [...video.textTracks].filter((track) => track.mode === 'showing');
      return { src: video.currentSrc, text: (track?.cues?.[0] as VTTCue | undefined)?.text };
    });
  expect(await play()).toEqual({ src: expect.stringMatching(/^blob:/), text: 'Wear a helmet' });
  expect(new Set(loaded)).toEqual(new Set(['master.m3u8', 'cover.jpg', '0.m3u8', '0.mp4']));
  await expect(next).toBeEnabled();

  // Without the versions, the video is watched as it was uploaded.
  await page.route('**/api/files/*/hls/*', (route) => route.fulfill({ status: 404 }));
  await page.reload();
  await expect(next).toBeDisabled();
  await expect(video).toHaveAttribute('src', /^\/api\/files\/[^/]+$/);
  expect(await play()).toEqual({ src: expect.stringMatching(/\/api\/files\/[^/]+$/), text: 'Wear a helmet' });
  await next.click();
  await expect(page.getByText('You have completed this course.')).toBeVisible();
});
