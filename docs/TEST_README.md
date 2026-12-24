# singbox-launcher tests

**🌐 Language**: English | [Русский](TEST_README.ru.md)

How the test suite is laid out and what to run. To count it:

```sh
find . -name '*_test.go' | wc -l          # test files
grep -rho '^func Test[A-Za-z0-9_]*' --include='*_test.go' . | wc -l   # test funcs
```

## Running the tests

### Locally: the build and your own test

```bash
go build ./...
go test ./core/config/subscription -run 'TestParseNode_VLESS' -count=1
```

A new or changed test is run by name; for a change in the registry or the corpus —
the corpus runner by name. The whole suite, whole packages and `go vet ./...` are not
run locally ([CONSTITUTION](../SPECS/CONSTITUTION.md) §8.1).

### The full run: CI

```bash
gh workflow run ci.yml --ref develop -f run_mode=tests
```

`ci.yml` does not start on a push to `develop`: the run is started by hand when a wave
of work is finished. Failures — `gh run view <ID> --log-failed`. The run modes are
described in [.github/workflows/README.md](../.github/workflows/README.md).

### The scripts CI calls

`build/test_linux.sh`, `build/test_darwin.sh` and `build/test_windows.bat` run the
suite on the three platforms. They exclude the packages that need OpenGL on a
headless runner (`/ui/`, `fyne.io`), set up the environment (CGO, PATH, GCC on
Windows), write a full log into `temp/<platform>/` and print the package list before
starting.

Tests under `/ui/` that open no window are run by name: the list is
`build/ui_tests.txt`. Add a new test there, otherwise CI does not run it.

| Parameter | Effect |
|---|---|
| `nopause` / `silent` | don't wait for a keypress at the end |
| `short` | short tests only |
| `run TestName` | a single test by name |
| trailing argument | package path (defaults to `./...`) |

## Where things live

| Area | Coverage |
|---|---|
| `core/config/subscription` | per-protocol URI parsers, share-URI round-trips, subscription-body classification, Xray JSON, sing-box JSON import, deduplication |
| `core/config` (all of it, `subscription` included) | plus outbound generation, node identity, the group contract, per-scheme emission |
| `core/build` | config assembly: DNS/route resolvers, preset expansion, outbound sync, SRS filenames |
| `core/state` | the state schema, v2–v10 load and migration, atomic save, the Load-time legacy projection of the canonical state |
| `core/services` | the remote-machine registry, Deploy resources, the proxy-operation transport, the SRS downloader |
| `core` (root) | core engines (`CoreBackend`), downloaders, rebuild from the nodes stored in the state, metadata refresh, integration tests |
| `core/template` | reading and validating the template, conditions, substitution, node loops |
| `core/backup` | export and import of LX Backup, rule links |
| `core/debugapi` | the Debug API routes, schema gates, the mutation log |
| `internal` | leaf utilities: locales, the traffic profiler, platform helpers, `wizardsync` |
| `ui` | **excluded from the scripts**, except the tests listed in `build/ui_tests.txt` — wizard business logic, models, machine-row formatting |
| `api` | the Clash API client |

## The contract corpus (shared with LxBox)

`contract/corpus/` holds golden fixtures that **both** apps run — the desktop
launcher (Go) and LxBox (Dart). A divergence there is an engine bug, not a
platform difference: the same subscription must yield the same nodes on both
sides. Layout ([contract/corpus/README.md](../contract/corpus/README.md)):

| Corpus | What it pins |
|---|---|
| `uri/` | share-URI → canonical node, per protocol |
| `template/` | the template language: `#if` / `#enable`, substitution, `#on_change` |
| `direction/` | Direction materialization ([SPEC 104](../SPECS/104-F-C-LAUNCHER_CHANNELS_MODEL/SPEC.md)) |
| `dns/` | DNS server materialization ([SPEC 109](../SPECS/109-F-C-DNS_FULL_CONFIGURATOR/SPEC.md)) |
| `body/` | subscription-body classification |
| `backup/` | LX Backup round-trip |
| `authored/` | a node body written by the user: what the registry only reports and what it fixes |
| `form/` | a node body → the fields of its form |
| `node_edit/` | an edit of a node's JSON → its source |
| `rule_tree/` | a rule as a tree of conditions → rule sets, tags, `route.rules` |
| `rule_dns/` | DNS options of a rule → DNS rules |
| `rule_link/` | rules shared by a link |
| `lxbox_link/` | links that add a subscription or a server |
| `successor/` | nodes of a config → their new form for the target core, and back |

Runners: `core/config/contract_test.go`, `core/config/contract_body_test.go`,
`core/config/contract_direction_test.go`, `core/config/contract_authored_test.go`,
`core/config/contract_form_test.go`, `core/template/contract_template_test.go`,
`core/build/contract_dns_test.go`, `core/build/contract_rule_dns_test.go`,
`core/build/contract_rule_tree_test.go`, `core/build/contract_node_loop_test.go`,
`core/build/successor_test.go`, `core/backup/corpus_test.go`,
`core/backup/rule_link_corpus_test.go`, `core/lxboxlink/link_corpus_test.go`,
`ui/configurator/tabs/contract_node_edit_test.go`.

> **`-update` is a reviewed diff, not a routine.** Every runner takes an `-update`
> flag that regenerates the `expected` files from current behaviour. Regenerating
> turns a behaviour change into "the tests pass" — so the diff is the review
> artifact: it shows exactly what the contract now promises. Never regenerate to
> make a red test green without reading what moved.

## Guard tests

Three tests stop a known class of drift from accumulating silently:

- `core/config/subscription/registry_sync_test.go` — every Go warning code must be
  declared in `contract/registry/warnings.json`, and a code that is never set on a
  node must be `severity: error` (i.e. the node is dropped and there is nothing to
  mark).
- `core/template/walker_parity_test.go` — runs the template corpus through the same path
  that builds `config.json`; no divergence from the expected results is allowed.
- `core/build/outbound_graph_sanitize_test.go` — the final dependency-graph pass. A
  new kind of edge between outbounds belongs in that shared pass, not in a fourth
  private check.

The invariants the suite exists to protect:

- **Emitter and parser travel in pairs.** A new scheme without an emission branch
  silently truncates a node to `{tag,type,server,server_port}` — every scheme has an
  emission test.
- **Share-URI round-trips.** node → `config.json` → share URI → node must not lose
  fields; `ErrShareURINotSupported` covers what cannot be encoded into a single URI
  (selectors, WireGuard with several peers, `detour` chains).
- **The config passes `sing-box check`.** Where the core is available, the generated
  config is validated by the real core rather than only compared against a golden file.
- **Locale completeness.** Not a test: `tools/l10n/l10n_check --strict` in CI fails when
  a key has no translation.
- **One broken element degrades alone.** A dangling reference or a dependency cycle
  makes the core reject the *whole* config, so the build sanitizer drops one element
  with a warning instead — guarded by `outbound_graph_sanitize_test.go`.

## Requirements

- **Go 1.26** or newer (`go.mod`). The legacy Win7 build pins Go 1.20 separately via
  `go.win7.mod` — its dependencies resolve differently, see [BUILD_WINDOWS.md](BUILD_WINDOWS.md).
- Dependencies downloaded (`go mod download`).
- For the GUI packages — `CGO_ENABLED=1` and GCC (MinGW-w64 / TDM-GCC on Windows).
  The Windows script looks for GCC in the usual places (`C:\msys64\mingw64\bin`) and
  adds it to PATH itself.

## Notes

- Tests are isolated: temporary files and directories are created under `t.TempDir()`;
  the shared per-run temp directory is `temp/<platform>/`, wiped at the start of a run.
- The `-count=1` flag in the scripts guarantees runs are not served from the result cache.
- No network needed: the integration tests (`core/integration_test.go`) work on
  subscription samples embedded in the code, not on live URLs.
