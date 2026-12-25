'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { parseReleaseTag, main } = require('../scripts/release-meta');

test('parseReleaseTag classifies stable versions as latest', () => {
  assert.deepEqual(parseReleaseTag('v0.2.0', '0.2.0'), {
    version: '0.2.0', prerelease: false, npmTag: 'latest',
  });
});

test('parseReleaseTag classifies rc versions as prerelease on rc dist-tag', () => {
  assert.deepEqual(parseReleaseTag('v0.2.0-rc.1', '0.2.0-rc.1'), {
    version: '0.2.0-rc.1', prerelease: true, npmTag: 'rc',
  });
  assert.deepEqual(parseReleaseTag('v1.0.0-rc.12', '1.0.0-rc.12'), {
    version: '1.0.0-rc.12', prerelease: true, npmTag: 'rc',
  });
});

test('parseReleaseTag rejects malformed or non-rc tags', () => {
  for (const tag of ['0.2.0', 'v0.2', 'v0.2.0-rc', 'v0.2.0-beta.1', 'v0.2.0-rc.01', 'v01.2.3', 'v0.2.0-rc.1.2']) {
    assert.throws(() => parseReleaseTag(tag, '0.2.0'), /invalid release tag/, tag);
  }
});

test('parseReleaseTag requires tag to match package.json version', () => {
  assert.throws(() => parseReleaseTag('v0.2.0', '0.2.0-rc.1'), /tag v0\.2\.0 != package\.json version 0\.2\.0-rc\.1/);
  assert.throws(() => parseReleaseTag('v0.2.0-rc.1', '0.2.0'), /tag v0\.2\.0-rc\.1 != package\.json version 0\.2\.0/);
});

function withPkg(version, fn) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'freshfish-release-'));
  try {
    const pkgPath = path.join(dir, 'package.json');
    fs.writeFileSync(pkgPath, JSON.stringify({ version }));
    return fn(pkgPath);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

test('main emits github step outputs for an rc tag', () => {
  let out = '', err = '';
  const code = withPkg('0.2.0-rc.1', (pkgPath) => main(['v0.2.0-rc.1'], {
    pkgPath,
    stdout: { write: (s) => { out += s; } },
    stderr: { write: (s) => { err += s; } },
  }));
  assert.equal(code, 0);
  assert.equal(err, '');
  assert.equal(out, 'version=0.2.0-rc.1\nprerelease=true\nnpm_tag=rc\n');
});

test('main emits github step outputs for a stable tag', () => {
  let out = '', err = '';
  const code = withPkg('0.2.0', (pkgPath) => main(['v0.2.0'], {
    pkgPath,
    stdout: { write: (s) => { out += s; } },
    stderr: { write: (s) => { err += s; } },
  }));
  assert.equal(code, 0);
  assert.equal(err, '');
  assert.equal(out, 'version=0.2.0\nprerelease=false\nnpm_tag=latest\n');
});

test('main reports version mismatch on stderr with exit code 1', () => {
  let out = '', err = '';
  const code = withPkg('0.2.0-rc.1', (pkgPath) => main(['v0.2.0'], {
    pkgPath,
    stdout: { write: (s) => { out += s; } },
    stderr: { write: (s) => { err += s; } },
  }));
  assert.equal(code, 1);
  assert.equal(out, '');
  assert.match(err, /^release-meta: tag v0\.2\.0 != package\.json version 0\.2\.0-rc\.1\n$/);
});
