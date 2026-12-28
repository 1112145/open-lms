// Only the isolated player needs the runtime. Keep it out of the main app bundle.
import { copyFileSync } from 'node:fs';

copyFileSync('node_modules/scorm-again/dist/scorm-again.min.js', 'build/scorm-again.min.js');
copyFileSync('node_modules/scorm-again/LICENSE', 'build/scorm-again.LICENSE.txt');
