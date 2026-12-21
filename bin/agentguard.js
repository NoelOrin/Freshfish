#!/usr/bin/env node
'use strict';

const path = require('node:path');
const { spawn } = require('node:child_process');
const { resolveTarget, binaryPath } = require('../lib/target');

function main() {
  const target = resolveTarget();
  if (!target) {
    process.stderr.write(
      'agentguard: unsupported platform ' + process.platform + ' ' + process.arch + '\n'
    );
    process.exit(2);
  }

  const bin = path.join(__dirname, '..', binaryPath(target));
  const child = spawn(bin, process.argv.slice(2), { stdio: 'inherit' });

  child.on('error', (err) => {
    process.stderr.write('agentguard: failed to start binary: ' + err.message + '\n');
    process.exit(2);
  });
  child.on('exit', (code, signal) => {
    if (signal) {
      process.kill(process.pid, signal);
    } else {
      process.exit(code === null ? 1 : code);
    }
  });
}

if (require.main === module) main();
module.exports = { main };
