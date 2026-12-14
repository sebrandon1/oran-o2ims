# Performance server

Home of the O-RAN `O2ims_InfrastructurePerformance` service. This directory is
being built in four parallel tracks; this README is the map so each track knows
where its files go and what it builds against. The service mirrors the alarms
layout, which is the template for every file here.

## Tracks and owners

| Track | Area | Owner |
|---|---|---|
| CLI & API | `cmd/`, `serve.go`, `migration.go`, `api/` (openapi + generated + handlers) | Juan |
| Persistence & config | `internal/db/`, `internal/serviceconfig/`, `internal/listener/` | Yaron |
| Catalog, scope & Thanos | `internal/pmdictionary/`, `internal/resolver/`, `internal/thanos/` | Brandon |
| Reporting & delivery | `internal/reporter/`, `internal/notifier_provider/` | Brandon |

Packaging (operator wiring, RBAC, bundle) is shared and lives outside this
directory.

## Layout

```text
internal/service/performance/
├── cmd/            root.go, serve.go, migrate.go
├── api/            openapi.yaml, generated/, server.go
├── serve.go        config, pgxpool, repo, middleware, router, graceful shutdown
├── migration.go    embedded migrations + StartMigration
└── internal/
    ├── db/                migrations, models, repo (+ mocks)
    ├── serviceconfig/     retention/deprecation cleanup ticker
    ├── listener/          pg_listener.go (LISTEN/NOTIFY)
    ├── pmdictionary/      curated definitions + PromQL mappings + overrides
    ├── resolver/          scope criteria to Thanos matchers, identity to owner
    ├── thanos/            HTTP PromQL client + thanosmock
    ├── evaluator/         one tick: render, query, validate, project, status
    ├── reporter/          per-subscription scheduling and state
    └── notifier_provider/ NOTIFICATION webhooks + STREAM producer
```

## Dependency direction

```text
cmd -> serve -> api -> internal/* strings
```

- Any `internal/*` package may import `common/*`.
- `common/*` must never import a service package, so the shared clients stay
  usable by every server.
- `internal/db` and `internal/thanos` must not import `api`; the API depends on
  repository interfaces, not the reverse.
- `pmdictionary` and `thanos` are dependency-free (standard library only).
  `resolver` imports `pmdictionary` and `common/clients/{clusterserver,resourceserver}`.

## Seams

| From | To | Contract |
|---|---|---|
| `api` | repo interfaces | `<Service>Repository` interface + mockgen, as in alarms |
| `api` / `reporter` | `resolver` | `resourceScopeCriteria` to `Scope` label values |
| `reporter` | `pmdictionary` + `resolver` | definition + scope to rendered PromQL |
| `reporter` | `thanos` | instant/range query to samples |
| `reporter` | `notifier_provider` | `PerformanceMeasurementReport` to webhook or STREAM |

## Current state

Implemented: `internal/pmdictionary` (with the reviewed `data/overrides.json`), `internal/resolver`,
`internal/thanos` (with `thanosmock`), and `internal/evaluator` (validation, projection, and the
one-tick `render -> query -> validate -> project` loop with `RUNNING`/`DEGRADED`/`FAILED`). The
`cmd` package has a root and a `serve` placeholder; nothing is registered in `main.go` yet, and
there is no `api/`, `db/`, `serviceconfig`, `listener`, `reporter` or `notifier_provider` package.

## Catalog data

`internal/pmdictionary/data/` embeds the four catalog JSON files copied from
[oran-o2ims#5313](https://github.com/openshift-kni/oran-o2ims/pull/5313) at
commit `b6b8da91`. It is about 1 MB embedded in the binary. `SOURCE.md` records
the provenance; refresh the four files together and update `pmdictionary.SourceCommit`.
`data/overrides.json` holds the reviewed per-mapping changes (a `sumBy` for
cluster totals, a disable for metrics removed from kube-state-metrics v2),
applied by `Load()` and re-checked against the catalog on every load.
