// Fails the build when the frontend's JavaScript grows past the limit in docs/technology.md.
// It counts every page, which is stricter than the target for learner pages alone.
import { globSync, statSync } from 'node:fs';

const limit = 150 * 1024;
const files = globSync('build/_app/**/*.js.gz');
const total = files.reduce((sum, file) => sum + statSync(file).size, 0);
console.log(`JavaScript, compressed: ${(total / 1024).toFixed(1)} KB of ${limit / 1024} KB`);
if (files.length === 0 || total > limit) process.exit(1);
