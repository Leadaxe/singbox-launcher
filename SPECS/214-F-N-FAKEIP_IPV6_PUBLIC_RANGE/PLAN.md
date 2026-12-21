# PLAN 214

1. `bin/wizard_template.json`: `default` переменной `inet6_range` пресета `fakeip` — `2001:2::/48`.
2. `core/build/fakeip_test.go`: ожидание умолчания — `2001:2::/48`.
3. Эталоны `core/build/testdata/wizard_template_config/*` — регенерация `go test ./core/build -run TestWizardTemplateConfigUnchanged -count=1 -update`; в диффе меняется только `inet6_range`.
4. `docs/release_notes/upcoming.md` — пункт EN/RU.
