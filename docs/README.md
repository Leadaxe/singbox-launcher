# singbox-launcher — documentation index

**🌐 Language**: English | [Русский](README.ru.md)

Every document in `docs/`, grouped by who reads it. Each one has a Russian
pair (`NAME.ru.md`).

## For users

| Document | What it covers |
|---|---|
| [TROUBLESHOOTING.md](TROUBLESHOOTING.md) | Known problems by platform: the core does not start, certificate errors, REALITY, detour, OpenVPN profiles, downloads, Linux TUN and capabilities |
| [DIRECTION_FILTERS.md](DIRECTION_FILTERS.md) | How a Direction picks its nodes: the filter syntax, invert, the default node, what happens when nothing matches |
| [TRAFFIC_PROFILER.md](TRAFFIC_PROFILER.md) | The Traffic Profiler: what it records and how to read it |
| [MIXINS.md](MIXINS.md) | Mixins: your own edits of the finished config, the path language, actions, errors |
| [AI_CHAT.md](AI_CHAT.md) | The AI chat: what the assistant may do, what leaves the computer and where it goes, what the server keeps |
| [AI_POLICY.md](AI_POLICY.md) | AI policy: who prepares the answers, what the assistant may take, who receives the data and how long it is kept |
| [DAEMON_AND_REMOTE.md](DAEMON_AND_REMOTE.md) | Running the core as a daemon, pairing and managing remote machines |
| [Protocols.md](Protocols.md) | Protocols and link formats: build tags, Xray JSON arrays, share links, input forms that are not links |
| [RDP_OPENGL.md](RDP_OPENGL.md) | Windows Server or a machine without a GPU over RDP: the window does not appear |
| [WIN7_OPENGL.md](WIN7_OPENGL.md) | Windows 7, legacy 32-bit build: OpenGL 2.1 problems |
| [SECURITY_MODEL.md](SECURITY_MODEL.md) | What runs with higher rights and by which rules; how to report a vulnerability |
| [LICENSE_NOTICE.md](LICENSE_NOTICE.md) | Third-party license notices (`wintun.dll`) |

## For VPN providers and template authors

| Document | What it covers |
|---|---|
| [WIZARD_TEMPLATE.md](WIZARD_TEMPLATE.md) | `wizard_template.json` syntax, for providers shipping their own template |
| [TEMPLATE_REFERENCE.md](TEMPLATE_REFERENCE.md) | What lives in the template and where each part ends up in the config |
| [ParserConfig.md](ParserConfig.md) | The old subscription parser reference. Outdated: it points to the current sources |

## For developers

| Document | What it covers |
|---|---|
| [ARCHITECTURE.md](ARCHITECTURE.md) | Layer model, architecture decisions, the project map |
| [ARCHITECTURE_PACKAGES.md](ARCHITECTURE_PACKAGES.md) | One line per Go package: what it is responsible for |
| [DATA_FLOW.md](DATA_FLOW.md) | Diagrams of the Configurator flows: load, save, build, preset toggle |
| [UI_STYLE.md](UI_STYLE.md) | The look of the windows: theme, explanations, the blue button, the settings block |
| [WIZARD_STATE.md](WIZARD_STATE.md) | `state.json`: schema versions, fields, migrations |
| [API.md](API.md) | The local Debug API with a curl cookbook |
| [TEST_README.md](TEST_README.md) | How the test suite is laid out and run |
| [BUILD_WINDOWS.md](BUILD_WINDOWS.md) | Building on Windows |
| [BUILD_LINUX.md](BUILD_LINUX.md) | Building on Linux |
| [RELEASE_PROCESS.md](RELEASE_PROCESS.md) | Stable releases and pre-releases |
| [PRODUCT_ANALYSIS.md](PRODUCT_ANALYSIS.md) | What the product does compared with other clients: routing, observability, remote control |

## Elsewhere in the repository

- [release_notes/](release_notes/) — notes for every version; `upcoming.md` collects
  changes for the next one.
- [screenshots/](screenshots/) — the images used in the README.
- [../SPECS/](../SPECS/) — feature and task specs, with the architectural
  invariants in [CONSTITUTION.md](../SPECS/CONSTITUTION.md) and the current
  behavior of sources, subscriptions, Directions and state in
  [SPECS/features/](../SPECS/features/README.md).
- [../contract/docs/generated/index.md](../contract/docs/generated/index.md) — the
  per-scheme field reference shared with L×Box, generated from the registry.
