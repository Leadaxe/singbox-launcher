# SPEC 198 — Network quality test in the Diagnostics window

Status: New · 01.12.2026 · task from PM (owner in the core session: «пусть появится интерфейс в приложениях под нее»).

## Goal

Give the core's network quality test (gRPC `StartNetworkQualityTest`, upstream analogue of macOS `networkQuality`) a UI: third tab **Network Quality** of the Diagnostics window of one core (Local in daemon mode, a Remote machine), next to **STUN [UDP]**.

## Core side (facts, sing-box-lx 1.14.6-lx.42)

- Method exists in `daemon/started_service.go` since lx.42 (upstream 1.14.6); lx.43 only changes STUN. No pin bump needed for this test (works with `1.14.6-lx.42`); the pin was moved to lx.43 by a separate commit for the STUN NAT timing fix, `internal/daemonpb` already has the messages.
- Request: `configURL` (empty → core default `https://mensura.cdn-apple.com/api/v1/gm/config`), `outboundTag` (empty → `route.final`, bypassing rules — core SPEC 139 not done yet), `serial`, `maxRuntimeSeconds` (0 → 20 s), `http3`.
- Flow: fetch config → idle latency (phase 0, not counted in max runtime) → download + upload in parallel (phases 1 and 2, `elapsedMs` restarts from 0 here and runs up to max runtime) → final event (`isFinal`, phase 3) or final event with `error`. gRPC status errors are possible too (unknown tag, `Unimplemented` on an old core).
- Capacity in **bits/s**; RPM = round trips per minute under load; `idleLatencyMs`.
- Accuracy per number: 0 low, 1 medium, 2 high. 0 is also the proto default, so accuracy is read only from the final event.

## Decisions (PM, 01.12)

1. Look and place — like the STUN tab: path select, Run, progress, result.
2. Path — only an explicit node or group (`ProxiesListIn(scope)`). No «Core: routing rules» item and **never an empty tag** (checked in the RPC layer too). The item is added later by default, as for STUN, when the core release with SPEC 139 is out.
3. Config — combobox from `network_quality_configs` of `core/services/assets/diagnostics_targets.json` (label, url; first = default, Apple); own http(s) address allowed. The asset is byte-equal with LxBox (task 778, sha256 cec42129…db82ab89).
4. Result — download and upload in Mbps, download and upload RPM, idle latency. Low accuracy marked next to the number (only **low**; medium and high unmarked).
5. `maxRuntimeSeconds = 20`; `serial` and `http3` stay off and are not in the UI.
6. UI texts in English only (+ `ru.json` translations as the repo requires).

UI decisions aligned with LxBox task 778 (ai PM, 01.12).

## Layout

```
Config      [ https://mensura.cdn-apple.com/api/v1/gm/config ▾ ]   (▾ Apple)
Through     [ node / group            ▾ ]
The test downloads and uploads for up to 20 s — noticeable on mobile data.
                                               [ ▶ Run ]   (while running: [ ■ Stop ])
[progress bar ──────────── 45%]
Measuring idle latency… | Measuring download and upload… | Done in 21 s
Download speed  123.4 Mbps
Upload speed     45.6 Mbps · low accuracy
Download RPM      850
Upload RPM        620
Idle latency       38 ms
```

- Rows appear as numbers arrive; zero during the run = not measured yet, row hidden.
- Stop cancels the stream (context); closing the window also cancels a running test.
- Error: red label «The core could not run the network quality test through %s: %v».
- Classic Local / no core: «Network quality test needs the daemon mode.»; machine without nodes: «No nodes or groups to test through.» (removed with the addendum: «Core: routing rules» is always there)

## UI strings (for approval)

| Key | RU |
|---|---|
| Network Quality | Качество сети |
| Config (exists) | Конфиг |
| The test downloads and uploads for up to %d s — noticeable on mobile data. | Тест качает вниз и вверх до %d с — заметно на мобильном трафике. |
| Config must be an http(s) address. | Config — адрес http(s). |
| Fetching the test config… | Загрузка конфига теста… |
| Measuring idle latency… | Замер задержки в покое… |
| Measuring download and upload… | Замер скорости вниз и вверх… |
| Done in %d s | Готово за %d с |
| Stopped. | Остановлено. |
| Download speed | Скорость вниз |
| Upload speed | Скорость вверх |
| Download RPM | RPM вниз |
| Upload RPM | RPM вверх |
| Idle latency | Задержка в покое |
| low accuracy | низкая точность |
| The core could not run the network quality test through %s: %v | Ядру не удалось провести тест качества сети через %s: %v |
| Network quality test needs the daemon mode. | Тесту качества сети нужен daemon-режим. |
| No nodes or groups to test through. | Нет узлов и групп для теста. |

(`Through`, `Run`, `Stop` already exist; `Download`/`Upload` exist as verbs, so the rows use their own keys.)

Known difference from LxBox 778 (accepted by ai PM 01.12): result rows are «Download speed» / «Upload speed», not «Download» / «Upload» — those keys are taken by verbs in `ru.json`.

## Out of scope

- Node Info → Diagnostics section (not asked).
- ~~«Core: routing rules» path — after core SPEC 139 release.~~ Done, see the addendum below.

## Addendum 02.12.2026: «Core: routing rules» (core 1.14.7-lx.44)

- The Through list starts with «Core: routing rules», selected by default, as on the STUN tab; nodes and groups follow. The item sends an empty `outboundTag`; the RPC layer no longer refuses it.
- Core 1.14.7-lx.44 (SPEC 139 §3.6 of the core) runs every connection of the test through the router: rules, sniffing, group selection, detours. An older core runs an empty tag on `route.final` without the rules — no version gate, as for STUN; the release notes name the core version.
- History rows and the error text name the item («Core: routing rules»), not the empty tag.
- RPM by rules is 21–38 % lower than through a node (the node connection setup lands in the TLS time); speed and idle latency match. Said in the release notes, not in the UI.
- The key «No nodes or groups to test through.» is gone with its branch.
