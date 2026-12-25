'use strict';

const fs = require('node:fs');
const path = require('node:path');

// Single source for release tag classification (stable or semver rc prerelease).
const TAG_RE = /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-rc\.(0|[1-9]\d*))?$/;

function parseReleaseTag(tag, pkgVersion) {
  const m = typeof tag === 'string' ? TAG_RE.exec(tag) : null;
  if (!m) throw new Error('invalid release tag ' + JSON.stringify(tag) + ': expected vX.Y.Z or vX.Y.Z-rc.N');
  const version = m[1] + '.' + m[2] + '.' + m[3] + (m[4] ? '-rc.' + m[4] : '');
  if (version !== pkgVersion) throw new Error('tag v' + version + ' != package.json version ' + pkgVersion);
  const prerelease = Boolean(m[4]);
  return { version, prerelease, npmTag: prerelease ? 'rc' : 'latest' };
}

function main(argv = process.argv.slice(2), deps = {}) {
  const out = deps.stdout || process.stdout;
  const err = deps.stderr || process.stderr;
  const pkgPath = deps.pkgPath || path.join(__dirname, '..', 'package.json');
  try {
    if (argv.length !== 1) throw new Error('usage: node scripts/release-meta.js <tag>');
    const pkg = JSON.parse(fs.readFileSync(pkgPath, 'utf8'));
    const info = parseReleaseTag(argv[0], pkg.version);
    out.write('version=' + info.version + '\nprerelease=' + info.prerelease + '\nnpm_tag=' + info.npmTag + '\n');
    return 0;
  } catch (e) {
    err.write('release-meta: ' + e.message + '\n');
    return 1;
  }
}

if (require.main === module) process.exitCode = main();
module.exports = { parseReleaseTag, main };
