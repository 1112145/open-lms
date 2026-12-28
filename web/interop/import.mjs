// Import ADL's 004-1 package into a new test tenant on a local CATAPULT player.
import { readFileSync } from 'node:fs';
import { randomUUID } from 'node:crypto';

const root = 'https://127.0.0.1:5398/api/v1/';
const auth = 'Basic ' + Buffer.from(process.env.CMI5_KEY + ':' + process.env.CMI5_SECRET).toString('base64');

async function post(path, data, authorization = auth) {
  const zip = Buffer.isBuffer(data);
  const response = await fetch(root + path, {
    method: 'POST',
    headers: { authorization, 'Content-Type': zip ? 'application/zip' : 'application/json' },
    body: zip ? data : JSON.stringify(data),
    redirect: 'error',
  });
  if (!response.ok) throw new Error(path + ' returned ' + response.status);
  return response.json();
}

const archive = readFileSync(process.argv[2]);
const { id: tenantId } = await post('tenant', { code: 'lms-' + randomUUID() });
const { token } = await post('auth', { tenantId, audience: 'open-lms' });
const course = await post('course', archive, 'Bearer ' + token);
console.log('CMI5_TENANT=' + tenantId);
console.log('TEST_CMI5_COURSE=' + course.id);
