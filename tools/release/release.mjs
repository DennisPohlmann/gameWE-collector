// Release run of .github/workflows/build.yml: @semantic-release/core with the
// plugins of .releaserc.json, without the semantic-release CLI (it bundles
// @semantic-release/npm and with it npm, which this repository never needs).
// Run from the repository root. Outside CI, or with --dry-run, nothing is
// committed, tagged, pushed or published.
import semanticRelease, { getLogger, resolveConfig, resolveEnvCi } from '@semantic-release/core';

const cwd = process.cwd();
const env = process.env;
const envCi = resolveEnvCi({ cwd, env });
const context = { cwd, env, envCi, stdout: process.stdout, stderr: process.stderr };
context.logger = getLogger(context);

const dryRun = process.argv.includes('--dry-run') || !envCi.isCi;
const { options, plugins } = await resolveConfig(context, { dryRun }, { buildPlugins: true });
if (dryRun) context.logger.warn('Dry run: nothing is committed, tagged, pushed or published.');

try {
  await semanticRelease({ context: { ...context, options }, plugins });
} catch {
  process.exitCode = 1; // core has already logged the error, with secrets masked
}
