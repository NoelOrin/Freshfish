'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { TARGETS, binaryPath } = require('../lib/target');

const ROOT = path.join(__dirname, '..');
const DIST = path.join(ROOT, 'dist');

/** Expected CI artifact filename for a target (see .github/workflows/build.yml). */
function sourceName(target) {
  const [os, arch] = target.split('-');
  return 'agentguard_' + os + '_' + arch + (os === 'windows' ? '.exe' : '');
}

function assemble() {
  let count = 0;
  for (const target of TARGETS) {
    const src = path.join(DIST, sourceName(target));
    if (!fs.existsSync(src)) {
      process.stderr.write('assemble: missing ' + path.relative(ROOT, src) + '\n');
      process.exitCode = 1;
      continue;
    }
    const dst = path.join(ROOT, binaryPath(target));
    fs.mkdirSync(path.dirname(dst), { recursive: true });
    fs.copyFileSync(src, dst);
    if (process.platform !== 'win32') fs.chmodSync(dst, 0o755);
    count++;
  }
  process.stdout.write('assembled ' + count + '/' + TARGETS.size + ' binaries\n');
  if (count !== TARGETS.size) process.exitCode = 1;
}

if (require.main === module) assemble();
module.exports = { assemble, sourceName };
