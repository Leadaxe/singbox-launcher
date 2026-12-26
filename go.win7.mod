module singbox-launcher

go 1.21

require (
	fyne.io/fyne/v2 v2.7.3
	fyne.io/systray v1.12.0
	github.com/dweymouth/fyne-tooltip v0.4.0
	github.com/fsnotify/fsnotify v1.9.0
	github.com/mitchellh/go-ps v1.0.0
	github.com/muhammadmuzzammil1998/jsonc v1.0.0
	github.com/pion/stun v0.6.1
	github.com/txthinking/socks5 v0.0.0-20251011041537-5c31f201a10e
	golang.org/x/sys v0.30.0
	google.golang.org/grpc v0.0.0-00010101000000-000000000000
	google.golang.org/protobuf v1.33.0
	github.com/ideaconnect/go-fyne-pretty-view/v2 v2.7.0
)

require (
	github.com/BurntSushi/toml v1.5.0 // indirect
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/fredbi/uri v1.1.1 // indirect
	github.com/fyne-io/gl-js v0.2.0 // indirect
	github.com/fyne-io/glfw-js v0.3.0 // indirect
	github.com/fyne-io/image v0.1.1 // indirect
	github.com/fyne-io/oksvg v0.2.0 // indirect
	github.com/go-gl/gl v0.0.0-20231021071112-07e5d0ea2e71 // indirect
	github.com/go-gl/glfw/v3.3/glfw v0.0.0-20240506104042-037f3cc74f2a // indirect
	github.com/go-text/render v0.2.0 // indirect
	github.com/go-text/typesetting v0.3.3 // indirect
	github.com/godbus/dbus/v5 v5.1.0 // indirect
	github.com/hack-pad/go-indexeddb v0.3.2 // indirect
	github.com/hack-pad/safejs v0.1.0 // indirect
	github.com/jeandeaual/go-locale v0.0.0-20250612000132-0ef82f21eade // indirect
	github.com/jsummers/gobmp v0.0.0-20230614200233-a9de23ed2e25 // indirect
	github.com/nfnt/resize v0.0.0-20180221191011-83c6a9932646 // indirect
	github.com/nicksnyder/go-i18n/v2 v2.5.1 // indirect
	github.com/patrickmn/go-cache v2.1.0+incompatible // indirect
	github.com/pion/dtls/v2 v2.2.7 // indirect
	github.com/pion/logging v0.2.2 // indirect
	github.com/pion/transport/v2 v2.2.1 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	github.com/rymdport/portal v0.4.2 // indirect
	github.com/srwiley/oksvg v0.0.0-20221011165216-be6e8873101c // indirect
	github.com/srwiley/rasterx v0.0.0-20220730225603-2ab79fcdd4ef // indirect
	github.com/stretchr/testify v1.11.1 // indirect
	github.com/txthinking/runnergroup v0.0.0-20210608031112-152c7c4432bf // indirect
	github.com/yuin/goldmark v1.7.8 // indirect
	golang.org/x/crypto v0.33.0 // indirect
	golang.org/x/image v0.24.0 // indirect
	golang.org/x/net v0.35.0 // indirect
	golang.org/x/text v0.22.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20240318140521-94a12d6c2237 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace golang.org/x/sys => golang.org/x/sys v0.25.0

// Win7 собирается на Go 1.20.14, а grpc v1.83 объявляет `go 1.25.0`.
// Шаг CI `go get -modfile=go.win7.mod ./...` резолвит ВСЕ пакеты модуля
// независимо от build-тегов, поэтому darwin-only daemon-код всё равно
// затягивает сюда grpc и поднимает директиву go.win7.mod до 1.25 — после
// чего Go 1.20 отказывается собирать модуль ("imported by a module that
// requires go 1.25"). Пин на последние версии, ещё совместимые с Go 1.20:
// grpc v1.64.1 объявляет go 1.19, protobuf v1.34.2 — go 1.20.
// В сам бинарь Win7 этот код не попадает, пин нужен только для резолва.
replace google.golang.org/grpc => google.golang.org/grpc v1.64.1

replace google.golang.org/protobuf => google.golang.org/protobuf v1.34.2

// JSON-редактор на go-fyne-pretty-view (fyne v2.8, go1.26) живёт за
// ограничением сборки `go1.26` и в Win7-бинарь не попадает, но тот же
// `go get ./...` резолвит и его импорт — и поднял бы fyne до v2.8.1 и
// golang.org/x/net до v0.59 (пакеты iter/cmp, нет в Go 1.20). Модуль
// подменён пустой заглушкой без зависимостей.
replace github.com/ideaconnect/go-fyne-pretty-view/v2 => ./build/win7stub/go-fyne-pretty-view

// Своя копия: задержка подсказки в библиотеке — константа внутреннего пакета.
replace github.com/dweymouth/fyne-tooltip => ./third_party/fyne-tooltip
