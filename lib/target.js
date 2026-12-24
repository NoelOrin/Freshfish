'use strict';

// Single source of truth for the platform -> build-target mapping.
// Keys match the CI matrix in .github/workflows/build.yml.
const TARGETS = new Set([
  'linux-amd64',
  'linux-arm64',
  'darwin-amd64',
  'darwin-arm64',
  'windows-amd64',
  'windows-arm64',
]);

const PLATFORM_ALIASES = { win32: 'windows' };
const ARCH_ALIASES = { x64: 'amd64', x86_64: 'amd64', arm64: 'arm64', aarch64: 'arm64' };

/** Resolve process.platform/process.arch (or explicit values) to a CI target key. */
function resolveTarget(platform = process.platform, arch = process.arch) {
  const os = PLATFORM_ALIASES[platform] || platform;
  const normalizedArch = ARCH_ALIASES[arch] || arch;
  const target = os + '-' + normalizedArch;
  return TARGETS.has(target) ? target : null;
}

/** Absolute path to the binary for a target, relative to the package root. */
function binaryPath(target) {
  const name = target.startsWith('windows-') ? 'agentguard.exe' : 'agentguard';
  return 'bin/targets/' + target + '/' + name;
}

module.exports = { TARGETS, resolveTarget, binaryPath };
