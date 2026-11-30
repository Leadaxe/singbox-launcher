# SPEC 195 — задачи

- [x] `core/certpin/certpin.go` — `FetchChain` (вся цепочка), `Fetch` поверх неё
- [x] `core/certpin/diagnose.go` — `ClassifyText`, `Diagnose`, `FetchIssuer` (AIA), `PEMLines`, `Names`; тест `TestDiagnoseChainClasses`
- [x] `core/openconnect_certfix.go` — поиск узла в состоянии цели, правка `tls`, применение (local / машина)
- [x] `core/events/payloads.go` — `StateSourceNodeFix`; `ui/configurator/configurator.go` — попап «перечитать» и на неё
- [x] `ui/servers_openconnect_certfix.go` — блок ошибки и кнопки; `ui/servers_node_openconnect_tab.go` — встраивание; `ui/servers_openconnect_auth.go` — класс в строке узла
- [x] `bin/locale/ru.json`, `docs/release_notes/upcoming.md`
- [x] Приёмка владельцем вживую 30.11.2026: на `🇮🇱 Forti Israel` (машина `home`) кнопка сработала
