import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const scriptPath = fileURLToPath(new URL('./check-changelog.sh', import.meta.url));

function check(version, changelog) {
  const dir = mkdtempSync(join(tmpdir(), 'check-changelog-'));
  try {
    writeFileSync(join(dir, 'CHANGELOG.md'), changelog);
    const run = spawnSync('sh', [scriptPath, version], { cwd: dir, encoding: 'utf-8' });
    return { status: run.status, stdout: run.stdout, stderr: run.stderr };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const good = `# Changelog

## 0.0.23 — 2026-12-03

### Novidades

- Colar com Ctrl+V agora traz imagem e arquivos da área de transferência como anexo, por R$ 0,46 (desconto de 20%).

## 0.0.22 — 2026-11-18

### Novidades

- Corrige #999 e cita @antigo e abc1234def5678 sem bloquear, pois é outra seção.
`;

test('accepts a clean section and ignores other sections', () => {
  const run = check('0.0.23', good);
  assert.equal(run.status, 0, run.stderr);
});

test('rejects a missing section', () => {
  const run = check('0.0.24', good);
  assert.notEqual(run.status, 0);
});

test('rejects a section without items', () => {
  const run = check('0.0.23', '## 0.0.23 — 2026-12-03\n\nSem itens.\n');
  assert.notEqual(run.status, 0);
});

test('rejects PR numbers', () => {
  const run = check('0.0.23', good.replace('por R$ 0,46', 'via #123 por R$ 0,46'));
  assert.notEqual(run.status, 0);
  assert.match(run.stderr, /número de PR/);
});

test('rejects commit hashes (long and short)', () => {
  for (const hash of ['abc1234def5678901234567890abcdef12345678', 'abc1234']) {
    const run = check('0.0.23', good.replace('por R$ 0,46', `no commit ${hash} por R$ 0,46`));
    assert.notEqual(run.status, 0, hash);
    assert.match(run.stderr, /hash de commit/);
  }
});

test('rejects authors but allows npm scopes', () => {
  const scoped = check('0.0.23', good.replace('como anexo', 'como anexo via @quebragalho/cli'));
  assert.equal(scoped.status, 0, scoped.stderr);
  const author = check('0.0.23', good.replace('como anexo', 'como anexo, por @fulano'));
  assert.notEqual(author.status, 0);
  assert.match(author.stderr, /autor/);
});

test('accepts prices, versions and dates', () => {
  const run = check('0.0.23', good);
  assert.equal(run.status, 0, run.stderr);
});
