'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { resolveTarget, binaryPath, TARGETS } = require('../lib/target');
const { sourceName } = require('../scripts/assemble-binaries');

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
  assert.equal(binaryPath('linux-amd64'), 'bin/targets/linux-amd64/agentguard');
  assert.equal(binaryPath('windows-amd64'), 'bin/targets/windows-amd64/agentguard.exe');
});

test('every target has a matching CI source filename', () => {
  for (const target of TARGETS) {
    const [os, arch] = target.split('-');
    const name = sourceName(target);
    assert.ok(name.startsWith('agentguard_' + os + '_' + arch));
    assert.equal(name.endsWith('.exe'), os === 'windows');
  }
});
