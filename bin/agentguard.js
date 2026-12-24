#!/usr/bin/env node
'use strict';

const path = require('node:path');
const os = require('node:os');
const { spawn } = require('node:child_process');
const { resolveTarget, binaryPath } = require('../lib/target');

function main({
  argv = process.argv.slice(2),
  platform = process.platform,
  arch = process.arch,
  resolve = resolveTarget,
  toBinaryPath = binaryPath,
  baseDir = path.join(__dirname, '..'),
  spawnChild = spawn,
  write = (msg) => process.stderr.write(msg),
  setExitCode = (code) => { process.exitCode = code; },
  raise = (signal) => process.kill(process.pid, signal),
  on = (event, fn) => process.on(event, fn),
  off = (event, fn) => process.removeListener(event, fn),
} = {}) {
  const target = resolve(platform, arch);
  if (!target) {
    write('agentguard: unsupported platform ' + platform + ' ' + arch + '\n');
    setExitCode(2);
    return null;
  }

  const bin = path.join(baseDir, toBinaryPath(target));
  const child = spawnChild(bin, argv, { stdio: 'inherit' });

  const forwardSigint = () => child.kill('SIGINT');
  const forwardSigterm = () => child.kill('SIGTERM');
  on('SIGINT', forwardSigint);
  on('SIGTERM', forwardSigterm);
  const detach = () => {
    off('SIGINT', forwardSigint);
    off('SIGTERM', forwardSigterm);
  };

  child.on('error', (err) => {
    detach();
    write('agentguard: failed to start binary: ' + err.message + '\n');
    setExitCode(2);
  });

  child.on('exit', (code, signal) => {
    detach();
    if (signal) {
      const num = os.constants.signals[signal];
      setExitCode(num === undefined ? 1 : 128 + num);
      raise(signal);
    } else {
      setExitCode(code === null ? 1 : code);
    }
  });

  return child;
}

if (require.main === module) main();
module.exports = { main };
