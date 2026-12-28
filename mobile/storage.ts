import * as SQLite from 'expo-sqlite';
import * as SecureStore from 'expo-secure-store';
import * as Crypto from 'expo-crypto';
import { read, type Credentials, type Page } from './sync';

export type Account = Credentials & { id: number; key: string };
const name = 'reader.db';
const accountKey = 'openlms.reader';
let database: SQLite.SQLiteDatabase | undefined;

export async function restore(): Promise<Account | null> {
  const json = await SecureStore.getItemAsync(accountKey);
  if (!json) return null;
  const account: Account = JSON.parse(json);
  if (!/^[0-9a-f]{64}$/.test(account.key)) throw new Error('Mã lưu trữ không hợp lệ.');
  database = await SQLite.openDatabaseAsync(name);
  await database.execAsync("PRAGMA key = \"x'" + account.key + "'\"");
  if (!await database.getFirstAsync('PRAGMA cipher_version')) {
    throw new Error('Ứng dụng này cần bản dựng hỗ trợ SQLCipher.');
  }
  await database.execAsync('CREATE TABLE IF NOT EXISTS pages (course INTEGER, lesson INTEGER, data TEXT, PRIMARY KEY(course,lesson))');
  return account;
}

export async function pair(input: Credentials, current: Account | null): Promise<Account> {
  const { id } = await read<{ id: number }>(input, 'me');
  if (!Number.isSafeInteger(id)) throw new Error('Tài khoản không hợp lệ.');
  if (current && (id !== current.id || input.origin !== current.origin)) {
    throw new Error('Cần xóa dữ liệu cũ trước khi đổi tài khoản.');
  }
  const key = current?.key ?? Array.from(await Crypto.getRandomBytesAsync(32), x => x.toString(16).padStart(2,'0')).join('');
  const account = { ...input, key, id };
  await SecureStore.setItemAsync(accountKey, JSON.stringify(account), { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY });
  if (current) return account;
  return (await restore())!;
}

export async function list(): Promise<Page[]> {
  const rows = await database!.getAllAsync<{data: string}>('SELECT data FROM pages ORDER BY course, lesson');
  return rows.map(row => JSON.parse(row.data));
}
export async function save(p: Page) {
  await database!.runAsync('INSERT OR REPLACE INTO pages VALUES(?,?,?)', p.course, p.lesson, JSON.stringify(p));
}
export async function erase() {
  await database?.closeAsync();
  database = undefined;
  await SQLite.deleteDatabaseAsync(name);
  await SecureStore.deleteItemAsync(accountKey);
}
