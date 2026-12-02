# SPEC 204 — план

- `core/build/preset_outbounds.go` — `CleanDanglingOutboundsInRouteRules(route, finalTags, DanglingRuleOptions{Names, DroppedGroups, Final})`: снимает правило и возвращает `[]RuleTargetMissing`. Увод на final остаётся только для `DroppedGroups`.
- `core/build/preset_merge.go` — `mergePresetsIntoRouteNamed`: имена правил по позиции в `route.rules[]`. `MergePresetsIntoRoute` — обёртка над ней.
- `core/build/route_losses.go` (новый) — накопитель `routeLosses`, `healRouteFinal` (final → vpn-1), `groupOutboundTags` (группы до санитайзера), типы `RuleTargetMissing` и `DNSDetourMissing`.
- `core/build/dns_detour_sanitize.go` — пары {server, detour} выпавших серверов в `dnsFailClosed.detours`.
- `core/build/build.go` — накопитель в `BuildContext`; `Result.RuleTargetsMissing`, `RouteFinalMissing`, `DNSDetoursMissing`.
- `core/build_report_feed.go` — `FeedBuildReportFromRouteLosses`: записи `emit_degraded` без источника. Зовут `core/rebuild.go` и `ui/configurator/business/create_config.go:BuildFinalReportConfig`.
- Тесты: `TestClean_DanglingRuleDroppedEvenWithFinal`, `TestBuildDropsDanglingRouteRefsLikeLxBox` (сборка целиком).
- Локаль: три строки с переводом. Контракт 1.1.195, release notes.
