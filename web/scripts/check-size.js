// Fails the build when learners would have to download more JavaScript than the limit in
// docs/technology.md. It counts everything needed to sign in, list courses and take a lesson,
// but not the pages for instructors and administrators, which load only when opened.
import { readFileSync, statSync } from 'node:fs';

const limit = 150 * 1024;
const manifest = JSON.parse(readFileSync('.svelte-kit/output/client/.vite/manifest.json', 'utf8'));
const learnerPages = ['login', 'forgot-password', 'set-password', 'guide/+page', '(auth)/sign-up', '(auth)/verify', '(app)/+page', '(app)/calendar', '(app)/announcements/+page', '(app)/learn/', '(app)/certificates', '+layout', '+error'];

const needed = new Set();
function add(key) {
  if (needed.has(key)) return;
  needed.add(key);
  for (const next of manifest[key].imports ?? []) add(next);
}
let pages = 0;
for (const [key, chunk] of Object.entries(manifest)) {
  if (!chunk.isEntry && !chunk.isDynamicEntry) continue;
  if (!/nodes\/\d+\.js$/.test(key)) {
    add(key);
    continue;
  }
  // Each node is a small file that names the page it loads.
  const source = readFileSync(key, 'utf8');
  if (learnerPages.some((page) => source.includes(page))) {
    add(key);
    pages++;
  }
}
const total = [...needed].reduce((sum, key) => sum + statSync(`build/${manifest[key].file}.gz`).size, 0);
console.log(`Learner JavaScript, compressed: ${(total / 1024).toFixed(1)} KB of ${limit / 1024} KB, ${pages} pages`);
if (pages < learnerPages.length || total > limit) process.exit(1);
