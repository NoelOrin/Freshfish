'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawnSync } = require('node:child_process');
const { resolveTarget, binaryPath, TARGETS } = require('../lib/target');
const { sourceName } = require('../scripts/assemble-binaries');
const { main } = require('../bin/freshfish.js');

const CLI = path.join(__dirname, '..', 'bin', 'freshfish.js');

// Drive main() in a fresh Node process with injected reporters: process.exit/kill
// can never take down the test runner, and every side effect is observable.
function runMain(deps = {}) {
  const script = [
    "'use strict';",
    'const { main } = require(' + JSON.stringify(CLI) + ');',
    'const seen = [];',
    'const deps = ' + JSON.stringify(deps) + ';',
    'const handlers = {};',
    "deps.write = (m) => seen.push(['write', m]);",
    "deps.setExitCode = (c) => seen.push(['code', c]);",
    "deps.raise = (s) => seen.push(['raise', s]);",
    "deps.on = (e, f) => { handlers[e] = f; seen.push(['on', e]); };",
    "deps.off = (e, f) => { if (handlers[e] === f) delete handlers[e]; seen.push(['off', e]); };",
    'const origSpawn = deps.spawnChild || require("node:child_process").spawn;',
    'deps.spawnChild = (bin, argv, opts) => {',
    '  const c = origSpawn(bin, argv, opts);',
    '  const kill = c.kill.bind(c);',
    "  c.kill = (s) => { seen.push(['kill', s]); return kill(s); };",
    '  return c;',
    '};',
    'const child = main(deps);',
    'for (const s of (deps.forward || [])) { if (handlers[s]) { seen.push(["recv", s]); handlers[s](s); } }',
    'let reported = false;',
    "const report = () => { if (reported) return; reported = true; process.stdout.write('@@' + JSON.stringify(seen) + '@@'); };",
    "if (child && typeof child.once === 'function') { child.once('exit', report); child.once('error', report); }",
    'else report();',
  ].join('\n');
  const r = spawnSync(process.execPath, ['-e', script], { encoding: 'utf8', timeout: 5000 });
  const m = /@@(.*)@@/.exec(r.stdout || '');
  return { status: r.status, signal: r.signal, stderr: r.stderr || '', seen: m ? JSON.parse(m[1]) : [] };
}

function withTempDir(fn) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'freshfish-test-'));
  try { return fn(dir); } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}

function makeStub(baseDir, target, body) {
  const abs = path.join(baseDir, binaryPath(target));
  fs.mkdirSync(path.dirname(abs), { recursive: true });
  fs.writeFileSync(abs, '#!/usr/bin/env node\n' + body + '\n', { mode: 0o755 });
  fs.chmodSync(abs, 0o755);
  return abs;
}

test('resolveTarget maps supported platforms and arch aliases', () => {
  assert.equal(resolveTarget('linux', 'x64'), 'linux-amd64');
  assert.equal(resolveTarget('linux', 'arm64'), 'linux-arm64');
  assert.equal(resolveTarget('darwin', 'x64'), 'darwin-amd64');
  assert.equal(resolveTarget('darwin', 'arm64'), 'darwin-arm64');
  assert.equal(resolveTarget('win32', 'x64'), 'windows-amd64');
  assert.equal(resolveTarget('win32', 'arm64'), 'windows-arm64');
});

test('resolveTarget rejects unsupported platform or arch', () => {
  assert.equal(resolveTarget('linux', 'mips'), null);
  assert.equal(resolveTarget('freebsd', 'x64'), null);
  assert.equal(resolveTarget('darwin', '386'), null);
});

test('binaryPath uses .exe only on windows', () => {
  assert.equal(binaryPath('linux-amd64'), 'bin/targets/linux-amd64/freshfish');
  assert.equal(binaryPath('windows-amd64'), 'bin/targets/windows-amd64/freshfish.exe');
});

test('every target has a matching CI source filename', () => {
  for (const target of TARGETS) {
    const [os, arch] = target.split('-');
    const name = sourceName(target);
    assert.ok(name.startsWith('freshfish_' + os + '_' + arch));
    assert.equal(name.endsWith('.exe'), os === 'windows');
  }
});

test('main reports unsupported platform with exit code 2 and never spawns', () => {
  const r = runMain({ platform: 'freebsd', arch: 'x64' });
  assert.deepEqual(r.seen, [
    ['write', 'freshfish: unsupported platform freebsd x64\n'],
    ['code', 2],
  ]);
});

test('main propagates the child exit code', () => {
  withTempDir((dir) => {
    makeStub(dir, 'linux-amd64', 'process.exit(7);');
    const r = runMain({ platform: 'linux', arch: 'x64', baseDir: dir });
    assert.ok(r.seen.some((e) => e[0] === 'code' && e[1] === 7), 'expected injected exit code 7');
  });
});

test('main re-raises a child signal and sets the 128+signal fallback', () => {
  withTempDir((dir) => {
    makeStub(dir, 'linux-amd64', "process.kill(process.pid, 'SIGTERM');");
    const r = runMain({ platform: 'linux', arch: 'x64', baseDir: dir });
    const expected = 128 + os.constants.signals.SIGTERM;
    assert.ok(r.seen.some((e) => e[0] === 'raise' && e[1] === 'SIGTERM'), 'expected re-raise');
    assert.ok(r.seen.some((e) => e[0] === 'code' && e[1] === expected), 'expected fallback ' + expected);
  });
});

test('main forwards SIGINT/SIGTERM to the child and detaches on exit', () => {
  withTempDir((dir) => {
    makeStub(dir, 'linux-amd64', "process.on('SIGINT', () => process.exit(0)); setInterval(() => {}, 1000);");
    const r = runMain({ platform: 'linux', arch: 'x64', baseDir: dir, forward: ['SIGINT'] });
    assert.ok(r.seen.some((e) => e[0] === 'on' && e[1] === 'SIGINT'));
    assert.ok(r.seen.some((e) => e[0] === 'on' && e[1] === 'SIGTERM'));
    assert.ok(r.seen.some((e) => e[0] === 'kill' && e[1] === 'SIGINT'), 'expected child.kill(SIGINT)');
    assert.ok(r.seen.some((e) => e[0] === 'off' && e[1] === 'SIGINT'), 'expected SIGINT listener removed');
    assert.ok(r.seen.some((e) => e[0] === 'off' && e[1] === 'SIGTERM'), 'expected SIGTERM listener removed');
  });
});

test('main reports a binary start failure with exit code 2 without a hard exit', () => {
  withTempDir((dir) => {
    const r = runMain({ platform: 'linux', arch: 'x64', baseDir: dir });
    assert.ok(r.seen.some((e) => e[0] === 'write' && /failed to start binary/.test(e[1])));
    assert.ok(r.seen.some((e) => e[0] === 'code' && e[1] === 2));
  });
});

test('release job binds the npm environment secret', () => {
  const workflow = fs.readFileSync(path.join(__dirname, '..', '.github', 'workflows', 'build.yml'), 'utf8');
  const release = workflow.split(/^  release:$/m)[1] || '';
  assert.match(release, /^    environment: npm$/m);
  assert.match(release, /NODE_AUTH_TOKEN: \$\{\{ secrets\.NPM_TOKEN \}\}/);
  assert.match(release, /git merge-base --is-ancestor "\$tag_sha" origin\/release/);
});

test('release job routes rc tags to rc dist-tag and prerelease', () => {
  const workflow = fs.readFileSync(path.join(__dirname, '..', '.github', 'workflows', 'build.yml'), 'utf8');
  const release = workflow.split(/^  release:$/m)[1] || '';
  assert.match(release, /node scripts\/release-meta\.js "\$GITHUB_REF_NAME" >> "\$GITHUB_OUTPUT"/);
  assert.match(release, /npm publish --access public --tag "\$NPM_TAG"/);
  assert.match(release, /NPM_TAG: \$\{\{ steps\.meta\.outputs\.npm_tag \}\}/);
  assert.match(release, /prerelease: \$\{\{ steps\.meta\.outputs\.prerelease == 'true' \}\}/);
});

test('docs workflow skips rc tags', () => {
  const workflow = fs.readFileSync(path.join(__dirname, '..', '.github', 'workflows', 'docs.yml'), 'utf8');
  assert.match(workflow, /if: \$\{\{ !contains\(github\.ref_name, '-rc\.'\) \}\}/);
});
