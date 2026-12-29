// Entry point for a disposable iOS simulator build only. The production entry
// point does not import this file. Reconnection goes through the real App.
import { useEffect, useState } from 'react';
import { Text } from 'react-native';
import App from '../App';
import { credentials, read, sync, type Page } from '../sync';
import { list, pair, restore, save } from '../storage';

const origin = 'https://localhost:10443';

async function report(event: string) {
  const response = await fetch(origin + '/fixture/' + event, { method: 'POST' });
  if (!response.ok) throw new Error(event);
}

// Native error messages can contain credentials, database queries or keys.
// Send only fixed diagnostic labels to the harness and CI logs.
function failure(error: unknown) {
  const message = String(error);
  if (/entitlement/i.test(message)) return 'failed-entitlement';
  if (/keychain|SecureStore/i.test(message)) return 'failed-keychain';
  if (/SQLCipher/i.test(message)) return 'failed-sqlcipher';
  if (/SQLite|database/i.test(message)) return 'failed-database';
  if (/fetch|network|abort/i.test(message)) return 'failed-network';
  if (/pairing lost/i.test(message)) return 'failed-restore';
  if (/cached page/i.test(message)) return 'failed-cache';
  if (/acknowledgements/i.test(message)) return 'failed-sync';
  return 'failed';
}

async function start(showReader: () => void) {
  const setup = await fetch(origin + '/fixture', { cache: 'no-store' });
  const { phase, token } = await setup.json();
  if (phase === 'download') {
    const user = await pair(credentials(origin, token), null);
    const { courses } = await read<{ courses: { id: number }[] }>(user, 'courses');
    for (const course of courses) {
      const path = 'courses/' + course.id;
      const { lessons } = await read<{ lessons: { id: number }[] }>(user, path);
      const page = await read<Page & { done: boolean }>(user, path + '/lessons/' + lessons[0].id);
      if (page.done) throw new Error('Unexpected initial completion');
      await save({ ...page, state: 'open' });
    }
    await report('disconnect');
    const pages = await list();
    if (pages.length !== 2) throw new Error('Two pages required');
    for (const page of pages) await save({ ...page, state: 'pending' });
    try {
      await sync(user, await list(), save);
    } catch {
      // The harness also verifies that the disconnected proxy saw this request.
      await report('queued');
      return;
    }
    throw new Error('Unexpected sync during outage');
  }

  if (phase === 'offline') {
    if (!await restore()) throw new Error('Pairing lost');
    const pages = await list();
    if (pages.length !== 2 || pages.some((p, i) =>
      p.state !== 'pending' || p.text.trim() !== (i === 0 ? 'Reading A' : 'Reading B'))) {
      throw new Error('Cached page or queue lost');
    }
    await report('restored');
    return;
  }

  if (phase !== 'reconnect') throw new Error('Unexpected phase');
  showReader();
  // Observe local acknowledgements without driving or calling sync ourselves.
  for (let i = 0; i < 180; i++) {
    await new Promise(resolve => setTimeout(resolve, 1000));
    const pages = await list().catch(() => [] as Page[]); // App may still be opening SQLCipher.
    if (pages.length === 2 && pages[0].state === 'done' && pages[1].state === 'outdated') {
      await report('synchronized');
      return;
    }
  }
  throw new Error('Missing acknowledgements');
}

export default function Simulator() {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    void start(() => setReady(true)).catch(error => report(failure(error)));
  }, []);
  return ready ? <App /> : <Text>Open LMS Reader</Text>;
}
