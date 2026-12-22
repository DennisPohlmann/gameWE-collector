# gameWE - collector: development

Building, testing and releasing the collector.

## Build and test

You need Go (version in `go.mod`, currently 1.27), `make` and GNU tar.

```bash
make test vet                 # tests and static checks
make build                    # build/linux-amd64/gamewe (ARCH=arm64|riscv64: build/linux-<arch>/gamewe)
make package                  # dist/gamewe-collector-<version>-linux-amd64.tar.gz (+ .sha256); ARCH=arm64|riscv64
make package-freebsd          # dist/gamewe-collector-<version>-freebsd-amd64.tar.gz (+ .sha256), no systemd unit
make package-windows          # dist/gamewe-collector-<version>-windows-amd64.zip (+ .sha256), needs zip; ARCH=arm64
make packages                 # all six archives of a release
make schema                   # after editing internal/schema/mysql/*.sql: regenerate internal/schema/postgres/ and mssql/
make licenses                 # after a dependency change: license texts and licenses/modules.json, then THIRD-PARTY-LICENSES.md
make docker                   # container image gamewe-collector:<version> (the build machine's platform)
```

`ARCH` picks the CPU (default `amd64`); the GeoIP download (`make geoip`)
always uses a binary for the build machine (`build/host/gamewe`). The image
for another platform needs no emulation: the build stages run on the build
machine and Go cross-compiles, the final stage only copies:

```bash
docker buildx build --platform linux/arm64 --build-arg VERSION=$(make -s version) -t gamewe-collector:arm64 .
```

The version comes from a `v*` git tag on HEAD, otherwise from `VERSION`. The
binary is static (`CGO_ENABLED=0`). GitHub Actions (`.github/workflows/build.yml`)
builds and tests every push (any branch) and every pull request the way a
release is built: the unit tests, govulncheck, actionlint, the integration
tests against MariaDB 11.4 + PostgreSQL 17 and MariaDB 12.3 + PostgreSQL 18
service containers (each with SQL Server 2022), the Helm chart (lint and `helm package`), go vet, the
unit tests and one install/start/stop of the service on a Windows x86_64
and a Windows ARM64 runner, go vet for the cross-built platforms
(linux/arm64, linux/riscv64, freebsd/amd64, windows/arm64), all six packages
(Linux amd64, arm64, riscv64, FreeBSD amd64, Windows amd64, arm64; kept as
one workflow artifact for 7 days) and the container image for linux/amd64,
linux/arm64 and linux/riscv64 (Trivy scan of each). Only a push to `main` (and the weekly run) pushes the image to
`ghcr.io/dennispohlmann/gamewe-collector` with the tag `edge`; nothing else is
published without a release run.

Windows-only code sits in `*_windows.go` files (Linux and the rest: `*_other.go`,
`//go:build !windows`; the terminal checks of the prompts in
`cmd/gamewe/term_unix.go` for Linux and FreeBSD): the default paths under `%ProgramData%`, the GeoIP
file read into memory (a mapped file cannot be replaced there), the service
(`cmd/gamewe/service_windows.go`, golang.org/x/sys/windows/svc) and the check
for a running service instead of `/proc` and systemd. `GOOS=windows go vet ./...`
checks it on Linux.

## Integration tests

`internal/collector/integration_test.go` runs three servers (two games),
interleaved and concurrent, against a real MariaDB / MySQL, PostgreSQL or SQL Server. It
**deletes all rows** of the database it is given, so use a scratch database
created with `init-db.sh` and `gamewe db migrate -f`:

```bash
GAMEWE_TEST_DB_TYPE=mysql GAMEWE_TEST_DB_HOST=127.0.0.1 GAMEWE_TEST_DB_PORT=3306 GAMEWE_TEST_DB_USER=gamewe \
GAMEWE_TEST_DB_PASSWORD=... GAMEWE_TEST_DB_NAME=hlstatsx_test GAMEWE_TEST_DB_WIPE=yes \
go test -race -tags integration ./internal/collector/
# PostgreSQL: GAMEWE_TEST_DB_TYPE=postgres GAMEWE_TEST_DB_PORT=5432 ...
# SQL Server: GAMEWE_TEST_DB_TYPE=mssql GAMEWE_TEST_DB_PORT=1433 ...
```

`internal/database/init_integration_test.go` checks databases freshly created
by both `init-db.sh` scripts and `gamewe db migrate` (it changes nothing that it does not undo): the
rights of `gamewe_web` and `gamewe_web_admin`, rows inserted without id as
`gamewe_web_admin`, and that both schemas have the same columns, NOT NULLs,
defaults, identity columns and primary keys:

```bash
GAMEWE_TEST_INIT_MYSQL=127.0.0.1:3306/gamewe_init GAMEWE_TEST_INIT_PG=127.0.0.1:5432/gamewe_init \
GAMEWE_TEST_WEB_PASSWORD=... GAMEWE_TEST_WEB_ADMIN_PASSWORD=... \
go test -tags integration -run Init ./internal/database/
```

The migration tests (`internal/database/migrate_integration_test.go`,
`cmd/gamewe/migrate_integration_test.go`) create and drop their own databases
`mig_*` with the server's admin account and run `gamewe db migrate` on a new
database, on the old HLstatsX structure gameWE started from
(`internal/database/testdata/hlstatsx-old.sql` plus synthetic rows), on
gameWE 0.2.0 / 0.2.1 databases, with missing rights, with two runs at the
same time, and the binary end to end (`run` refuses an old schema with exit
code 1 with `database.auto_migrate: false`, `db migrate -n` / `-f` / the
question, `run` starts afterwards; `run` migrates a new database itself with
`auto_migrate`, refuses an HLstatsX database without versions and stops on
missing rights). `TestMigrateMaintenance` and `TestMigrateDBCommands` cover
`gamewe db init`, `purge`, `optimize`, `reset` and `drop` (questions, `--force`
and its older name `-yes`, `--dry-run`, a running collector, the missing DROP
right on MariaDB); `TestMigrateJobCommands` the job commands (`inactive`,
`awards`, `serverinfo`, the admin commands, `simulate`, `geoip-update`)
without a terminal, with `--force` and `--dry-run`. New commands that change
something use `changeFlags` and `approve` (`cmd/gamewe/confirm.go`). Whatever
runs the binary without a terminal (the Makefile: `make geoip` / `make
package`, the workflow, scripts) passes `--force` to such commands;
`TestMakefileForce` checks the Makefile (v0.15.0 had no archive and no image
because `make geoip` asked).
`TestMigrateCollectorLock` (`internal/database/running_integration_test.go`)
and `TestMigrateRefusesRunningCollector` cover the collector lock (migrate
refuses while `gamewe run` holds the lock, while only the lock of a collector
elsewhere is held, and while a `gamewe run` without lock runs here (the test
binary re-started with that command line, `fakeRun`); a fresh heartbeat alone
is only noted; the lock comes back after its connection was killed); the
messages and their commands, the `/proc` scan (a fake proc directory and the
real one) and the cgroup parsing are unit tests (`cmd/gamewe/running_test.go`,
`internal/localrun`), the lock timeout on a table another session holds, the progress
lines and Ctrl-C while a step waits. `TestAskTerminalWithoutICRNL`
(`cmd/gamewe/term_linux_test.go`) answers a question on a pseudo terminal
with `icrnl` off. They
also set the passwords of the users `gamewe`, `gamewe_web` and
`gamewe_web_admin` (`COLLECTOR_PASSWORD`, `WEB_PASSWORD`,
`WEB_ADMIN_PASSWORD`): only point them at a throwaway server.

```bash
GAMEWE_TEST_MIGRATE_TYPE=mysql GAMEWE_TEST_MIGRATE_HOST=127.0.0.1 GAMEWE_TEST_MIGRATE_PORT=3306 \
GAMEWE_TEST_MIGRATE_ADMIN_USER=root GAMEWE_TEST_MIGRATE_ADMIN_PASSWORD=... \
go test -p 1 -tags integration -run Migrate ./internal/database/ ./cmd/gamewe/
# PostgreSQL: GAMEWE_TEST_MIGRATE_TYPE=postgres ... ADMIN_USER=postgres
# SQL Server: GAMEWE_TEST_MIGRATE_TYPE=mssql ... ADMIN_USER=sa (a test container:
#   docker run -e ACCEPT_EULA=Y -e MSSQL_SA_PASSWORD=... -p 1433:1433 mcr.microsoft.com/mssql/server:2022-latest)
```

CI runs all of them against both MariaDB / PostgreSQL pairs of service
containers and SQL Server (`GAMEWE_TEST_INIT_MSSQL` for the init test).

`gamewe db convert` has its own tests (`cmd/gamewe/convert_integration_test.go`,
MariaDB only, same environment). They need the schema of HLstatsX:CE 1.7
(`sql/install.sql` of HLstatsX:CE, not part of this repository) and skip
without it; they create the CE databases `conv_ce*` with test data (names
in many scripts, events around both summer time changes, a latin1 variant
with double-encoded UTF-8) and the gameWE databases `conv_gw*`, convert,
compare rows and samples, check that CE is unchanged (`CHECKSUM TABLE`)
and start the collector on the result:

```bash
GAMEWE_TEST_CE_SCHEMA=/path/to/hlstatsx-ce-install.sql GAMEWE_TEST_MIGRATE_TYPE=mysql ... \
go test -p 1 -tags integration -run Convert -v ./cmd/gamewe/
```

The SQL script `docs/migration/hlstatsx-ce-to-gamewe.sql` does the same
conversion; after a change to one of them, run both on the same CE data
and compare the two gameWE databases.

### Adding a migration

The target schema lives in `internal/schema/mysql/` (`schema.sql`,
`seed.sql`, `grants.sql`, compiled into the binary with go:embed); the
PostgreSQL files in `internal/schema/postgres/` are generated from them. The
versions are the list `Migrations` in `internal/database/migrations.go`.
There are no SQL files per migration and no dialect variants to write: a
migration names *what* an older database needs, the definitions come from the
schema files, and the migrator builds the DDL per dialect (one `ALTER TABLE`
per table on MariaDB, `ADD COLUMN IF NOT EXISTS` / `CREATE INDEX IF NOT EXISTS`
on PostgreSQL), each step only if the information_schema says it is missing.

Example, a new column `hlstats_Servers.log_secret`:

1. Add the column (or index, or table) to `internal/schema/mysql/schema.sql`,
   in the `mariadb-dump` format of the file (one column or key per line,
   backquoted names). A new table also needs its rights in `grants.sql`
   (`TestWebUserGrants` fails without); a column the public web must not read
   (a secret) goes into the column list exclusion of `gamewe_web` there, like
   `rcon_password`.
2. `make schema` (regenerates the PostgreSQL and SQL Server files;
   `TestPostgresFilesUpToDate` fails if you forget).
3. Append to `Migrations`, with the next version number (no gaps, never reuse
   one), a short kebab-case `Name` and a one-line `Desc` for the plan:
   ```go
   {Version: 4, Name: "server-log-secret", Desc: "column hlstats_Servers.log_secret (...)", Sync: true},
   ```
   `Sync` adds every table, column and index of the schema the database
   lacks. `Seed: true` additionally loads `seed.sql` (only `INSERT IGNORE`:
   missing rows; use it when you added reference data). `Drop` lists indexes
   a new one replaces (dropped only once the replacement exists).
   `RankingAwards` lists award codes that rankings (css1 of css, ...) copy
   with their ribbons from their template, which `Seed` does not reach. Anything
   else (data fixes, type changes) needs new code in `migrate.go` and must
   stay idempotent and never delete user data.
4. Never change a migration that was released: its checksum is recorded,
   `gamewe db status` warns about a difference. Write a new one.
5. Tests: `go test ./internal/schema/ ./internal/database/ ./tools/...` (schema
   parsing, all dialects equal, plan steps), then the integration tests
   against throwaway MariaDB, PostgreSQL and SQL Server containers (above,
   `-run Migrate`): a new database and every upgrade path must end up to
   date, a second run must be a no-op. Add a case to
   `internal/database/migrate_integration_test.go` if the migration does more
   than `Sync`.
6. Docs: the version table in [DATABASE.md](DATABASE.md#schema-versions-and-upgrades)
   and, for a new column, [DB-SEMANTICS.md](DB-SEMANTICS.md).
7. When the website needs the migration: raise `MIN_SCHEMA` in gameWE-web's
   `src/lib/collector-status.ts` to the new version, so its admin area warns
   while a database is older. A new `gamewe_*` key the website stores in
   `hlstats_Options` goes into `WebKeys` (`internal/settings/settings.go`) in
   the same push pair; `TestWebSourceKeys` in CI reads gameWE-web's `main`
   (a missing key warns on a push and stops a release; locally it only runs
   with `GAMEWE_WEB_SRC` set to the absolute path of a gameWE-web checkout).

## Releases

Releases are made by [semantic-release](https://semantic-release.gitbook.io/)
(`.releaserc.json`) in the same workflow; nobody tags by hand. The workflow
runs its engine `@semantic-release/core` with the plugins of `.releaserc.json`
through `tools/release/release.mjs` (node >= 26.13; outside CI it only does a
dry run: `npm ci --prefix tools/release && node tools/release/release.mjs`). Pushing to
`main` does not release: a release is started by hand on `main`, in GitHub
under Actions → build → Run workflow with `release` ticked, or with
`gh workflow run build.yml --ref main -f release=true`. Run the `release-security-gate` skill
first. The run builds and tests everything again; only
when that passed does semantic-release read the
[Conventional Commits](https://www.conventionalcommits.org/) since the last
tag and decide the next version:

| Commit | Release |
|---|---|
| `feat: ...` | minor (0.1.0 → 0.2.0) |
| `fix: ...` (also `fix(security): ...`), `perf: ...` | patch (0.1.0 → 0.1.1) |
| `feat!: ...`, `fix!: ...` or a `BREAKING CHANGE:` footer | major (0.1.0 → 1.0.0) |
| `docs`, `chore`, `ci`, `build`, `test`, `refactor`, `style` | no release |

A run with `release` ticked that makes no release (no such commit since the
last tag, or `main` moved on while the run was checking) fails at the step
`stop if nothing was released`; start it again once there is something to
release.

For a release it writes `VERSION`, the `version` and `appVersion` of the
Helm chart (`charts/gamewe-collector/Chart.yaml`) and `CHANGELOG.md`,
commits them as `chore(release): vX.Y.Z [skip ci]`, tags `vX.Y.Z` and
creates the GitHub release as a draft. The workflow then builds that tag, uploads the
archive and its `.sha256` to the release and pushes the image tags
`<version>`, `<major>.<minor>` and `latest`; the job `chart` publishes the
Helm chart as `oci://ghcr.io/<owner>/charts/gamewe-collector` and as a
`.tgz` in the release (every build lints it, `go test ./charts` checks that
its version is the collector's); the job `publish` then makes the release
public. The release stays a draft until all files are in it, so it never shows up
incomplete; if a job fails, re-run the failed jobs of that run. Never edit `VERSION`, `Chart.yaml`'s
versions or `CHANGELOG.md` by hand.
