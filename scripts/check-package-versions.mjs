#!/usr/bin/env node
// check-package-versions.mjs: fail when the root package.json version and the
// root package-lock.json versions disagree.
//
// The 0.0.26 release shipped package.json at 0.0.26 with the lockfile still at
// 0.0.25, so two sources of truth disagreed about the shipped version (and the
// next `npm install` silently rewrote the lockfile). CI runs this on every PR
// (minimum-versions job in .github/workflows/ci.yml); the release checklist in
// docs/RELEASING.md keeps the files in sync at the source.
//
// No dependencies beyond the Node standard library.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = dirname(dirname(fileURLToPath(import.meta.url)));

function readManifest(name) {
  const path = join(root, name);
  let raw;
  try {
    raw = readFileSync(path, 'utf8');
  } catch (err) {
    console.error(`check-package-versions: cannot read ${name}: ${err.message}`);
    process.exit(1);
  }
  try {
    return JSON.parse(raw);
  } catch (err) {
    console.error(`check-package-versions: ${name} is not valid JSON: ${err.message}`);
    process.exit(1);
  }
}

const pkg = readManifest('package.json');
const lock = readManifest('package-lock.json');

const failures = [];
function check(label, actual, want) {
  if (typeof actual !== 'string' || actual.length === 0) {
    failures.push(`${label} has no version string`);
  } else if (actual !== want) {
    failures.push(`${label} is ${actual}, want ${want}`);
  }
}

check('package.json version', pkg.version, pkg.version);
check('package-lock.json version', lock.version, pkg.version);
check('package-lock.json packages[""].version', lock.packages?.['']?.version, pkg.version);

if (failures.length > 0) {
  for (const failure of failures) {
    console.error(`check-package-versions: ${failure}`);
  }
  console.error(
    'check-package-versions: run `npm install --package-lock-only` after bumping package.json (see docs/RELEASING.md).',
  );
  process.exit(1);
}

console.log(`check-package-versions: OK (${pkg.version})`);
