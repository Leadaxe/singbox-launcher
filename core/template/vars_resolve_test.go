package template

import (
	"encoding/json"
	"runtime"
	"testing"
)

func TestVarDefaultValueForPlatform_win7AndOther(t *testing.T) {
	v := VarDefaultValue{PerPlatform: map[string]interface{}{"win7": "gvisor", "default": "system"}}
	if got := v.ForTarget(TargetSpec{GOOS: "windows", GOARCH: "386"}.Normalized()); got != "gvisor" {
		t.Fatalf("windows/386: %q", got)
	}
	if got := v.ForTarget(TargetSpec{GOOS: "linux", GOARCH: "amd64"}.Normalized()); got != "system" {
		t.Fatalf("linux: %q", got)
	}
}

func TestResolveTemplateVars_tunStackPerPlatformDefault(t *testing.T) {
	raw := `[{"name":"tun_stack","type":"enum","default_value":{"win7":"gvisor","default":"system"}}]`
	var vars []TemplateVar
	if err := json.Unmarshal([]byte(raw), &vars); err != nil {
		t.Fatal(err)
	}
	res := ResolveTemplateVars(vars, nil, nil)
	want := "system"
	if runtime.GOOS == "windows" && runtime.GOARCH == "386" {
		want = "gvisor"
	}
	if res["tun_stack"].Scalar != want {
		t.Fatalf("tun_stack: got %q want %q", res["tun_stack"].Scalar, want)
	}
}

func TestVarUISatisfiedFor_if(t *testing.T) {
	vars := []TemplateVar{
		{Name: "tun", Type: "bool"},
		{Name: "x", Type: "text"},
	}
	vi := VarIndex(vars)
	res := map[string]ResolvedVar{"tun": {Scalar: "true"}}
	if !VarUISatisfiedFor(TemplateVar{If: []string{"tun"}}, vi, res, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Fatal("tun true")
	}
	if VarUISatisfiedFor(TemplateVar{If: []string{"tun"}}, vi, map[string]ResolvedVar{"tun": {Scalar: "false"}}, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Fatal("tun false")
	}
	if VarUISatisfiedFor(TemplateVar{If: []string{"x"}}, vi, res, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Fatal("non-bool in if")
	}
}

func TestVarUISatisfiedFor_if_falseWhenVarNotOnGOOSEvenIfResolvedTrue(t *testing.T) {
	vi := VarIndex([]TemplateVar{
		{Name: "tun", Type: "bool", Platforms: []string{"darwin"}},
	})
	res := map[string]ResolvedVar{"tun": {Scalar: "true"}}
	if VarUISatisfiedFor(TemplateVar{If: []string{"tun"}}, vi, res, TargetSpec{GOOS: "linux"}.Normalized()) {
		t.Fatal("if [tun]: on linux darwin-only var must be false, not use resolved true")
	}
}

func TestVarUISatisfiedFor_ifOr(t *testing.T) {
	vi := VarIndex([]TemplateVar{
		{Name: "tun_builtin", Type: "bool", Platforms: []string{"windows", "linux"}},
		{Name: "tun", Type: "bool", Platforms: []string{"darwin"}},
		{Name: "mtu", Type: "text", IfOr: []string{"tun_builtin", "tun"}},
	})
	res := map[string]ResolvedVar{
		"tun_builtin": {Scalar: "true"},
		"tun":         {Scalar: "false"},
	}
	v := TemplateVar{Name: "mtu", Type: "text", IfOr: []string{"tun_builtin", "tun"}}
	if !VarUISatisfiedFor(v, vi, res, TargetSpec{GOOS: "linux"}.Normalized()) {
		t.Fatal("linux: tun_builtin true → row enabled")
	}
	if VarUISatisfiedFor(v, vi, res, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Fatal("darwin: tun false → row disabled")
	}
}

// SPEC 107: `if` и `if_or` на одном носителе больше не считаются ошибкой —
// части объединяются через and (§7), как и подразумевал автор такого шаблона.
// Прежнее поведение (всегда false) молча гасило строку целиком.
func TestVarUISatisfiedFor_ifAndIfOrCombine(t *testing.T) {
	vi := VarIndex([]TemplateVar{{Name: "a", Type: "bool"}, {Name: "b", Type: "bool"}})
	v := TemplateVar{Name: "z", Type: "text", If: []string{"a"}, IfOr: []string{"b"}}

	both := map[string]ResolvedVar{"a": {Scalar: "true"}, "b": {Scalar: "true"}}
	if !VarUISatisfiedFor(v, vi, both, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Error("обе части истинны → строка активна")
	}
	andFalse := map[string]ResolvedVar{"a": {Scalar: "false"}, "b": {Scalar: "true"}}
	if VarUISatisfiedFor(v, vi, andFalse, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Error("ложная if-часть гасит строку")
	}
	orFalse := map[string]ResolvedVar{"a": {Scalar: "true"}, "b": {Scalar: "false"}}
	if VarUISatisfiedFor(v, vi, orFalse, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Error("ложная if_or-часть гасит строку")
	}
}

// SPEC 107: гейт #enable у переменной шаблона — тот же движок условий.
func TestVarUISatisfiedFor_enableGate(t *testing.T) {
	vi := VarIndex([]TemplateVar{{Name: "a", Type: "bool"}, {Name: "b", Type: "bool"}})
	res := map[string]ResolvedVar{"a": {Scalar: "false"}, "b": {Scalar: "true"}}

	v := TemplateVar{Name: "z", Type: "text", Enable: []byte(`{"or":["@a","@b"]}`)}
	if !VarUISatisfiedFor(v, vi, res, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Error("or с одной истинной частью → строка активна")
	}
	nested := TemplateVar{Name: "z", Type: "text",
		Enable: []byte(`{"and":["@b",{"or":["@a","@b"]}]}`)}
	if !VarUISatisfiedFor(nested, vi, res, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Error("вложенный or внутри and не вычислился")
	}
	deps := nested.GateDeps()
	if len(deps) != 2 || deps[0] != "a" || deps[1] != "b" {
		t.Errorf("deps гейта: %v, ожидалось [a b]", deps)
	}
}

func TestVarUISatisfiedFor_if_AND_falseWhenOneOperandNotOnGOOS(t *testing.T) {
	vi := VarIndex([]TemplateVar{
		{Name: "tun_builtin", Type: "bool", Platforms: []string{"windows", "linux"}},
		{Name: "tun", Type: "bool", Platforms: []string{"darwin"}},
	})
	res := map[string]ResolvedVar{
		"tun_builtin": {Scalar: "true"},
		"tun":         {Scalar: "true"},
	}
	if VarUISatisfiedFor(TemplateVar{If: []string{"tun_builtin", "tun"}}, vi, res, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Fatal("darwin: tun_builtin not on GOOS → AND must be false")
	}
	if VarUISatisfiedFor(TemplateVar{If: []string{"tun_builtin", "tun"}}, vi, res, TargetSpec{GOOS: "linux"}.Normalized()) {
		t.Fatal("linux: tun not on GOOS → AND must be false")
	}
	if VarUISatisfiedFor(TemplateVar{If: []string{"tun_builtin", "tun"}}, vi, res, TargetSpec{GOOS: "windows"}.Normalized()) {
		t.Fatal("windows: tun not on GOOS → AND must be false")
	}
}

func TestVarUISatisfiedFor_ifOrPlatforms(t *testing.T) {
	vi := VarIndex([]TemplateVar{
		{Name: "tun_builtin", Type: "bool", Platforms: []string{"windows", "linux"}},
		{Name: "tun", Type: "bool", Platforms: []string{"darwin"}},
	})
	res := map[string]ResolvedVar{
		"tun_builtin": {Scalar: "true"},
		"tun":         {Scalar: "true"},
	}
	if !VarUISatisfiedFor(TemplateVar{IfOr: []string{"tun_builtin", "tun"}}, vi, res, TargetSpec{GOOS: "windows"}.Normalized()) {
		t.Fatal("windows: tun_builtin wins")
	}
	if !VarUISatisfiedFor(TemplateVar{IfOr: []string{"tun_builtin", "tun"}}, vi, res, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Fatal("darwin: tun wins")
	}
	resOff := map[string]ResolvedVar{
		"tun_builtin": {Scalar: "true"},
		"tun":         {Scalar: "false"},
	}
	if VarUISatisfiedFor(TemplateVar{IfOr: []string{"tun_builtin", "tun"}}, vi, resOff, TargetSpec{GOOS: "darwin"}.Normalized()) {
		t.Fatal("darwin tun false: neither branch for macOS TUN")
	}
	if !VarUISatisfiedFor(TemplateVar{IfOr: []string{"tun_builtin", "tun"}}, vi, resOff, TargetSpec{GOOS: "linux"}.Normalized()) {
		t.Fatal("linux: tun_builtin still true")
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (n int, err error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

func TestMaybeGenerateSecrets(t *testing.T) {
	old := SecretReader
	defer func() { SecretReader = old }()
	SecretReader = zeroReader{}

	vars := []TemplateVar{{Name: "clash_secret", Type: "secret"}}
	m := map[string]ResolvedVar{
		"clash_secret": {Scalar: "CHANGE_THIS_TO_YOUR_SECRET_TOKEN"},
	}
	MaybeGenerateSecrets(vars, m)
	if len(m["clash_secret"].Scalar) != 16 {
		t.Fatalf("len %d: %q", len(m["clash_secret"].Scalar), m["clash_secret"].Scalar)
	}
	if m["clash_secret"].Scalar != "AAAAAAAAAAAAAAAA" {
		t.Fatalf("deterministic secret: %q", m["clash_secret"].Scalar)
	}
}

// SPEC 067 follow-up: MaybeGenerateSecrets обобщён на ВСЕ type:"secret" vars.
func TestMaybeGenerateSecrets_AllSecretVars(t *testing.T) {
	old := SecretReader
	defer func() { SecretReader = old }()
	SecretReader = zeroReader{}

	vars := []TemplateVar{
		{Name: "clash_secret", Type: "secret"},
		{Name: "proxy_in_password", Type: "secret"},
		{Name: "proxy_in_username", Type: "text"}, // НЕ secret — не трогаем
	}
	m := map[string]ResolvedVar{
		"clash_secret":      {Scalar: "CHANGE_THIS_X"}, // плейсхолдер → генерим
		"proxy_in_password": {Scalar: ""},              // пусто → генерим
		"proxy_in_username": {Scalar: ""},              // text → остаётся пустым
	}
	MaybeGenerateSecrets(vars, m)
	if m["clash_secret"].Scalar != "AAAAAAAAAAAAAAAA" {
		t.Fatalf("clash_secret not generated: %q", m["clash_secret"].Scalar)
	}
	if m["proxy_in_password"].Scalar != "AAAAAAAAAAAAAAAA" {
		t.Fatalf("proxy_in_password not generated: %q", m["proxy_in_password"].Scalar)
	}
	if m["proxy_in_username"].Scalar != "" {
		t.Fatalf("non-secret var must stay untouched: %q", m["proxy_in_username"].Scalar)
	}
}

// Уже разрешённый секрет (не пусто, не плейсхолдер) не перегенерируется.
func TestMaybeGenerateSecrets_PreservesResolved(t *testing.T) {
	vars := []TemplateVar{{Name: "clash_secret", Type: "secret"}}
	m := map[string]ResolvedVar{"clash_secret": {Scalar: "userPickedValue"}}
	MaybeGenerateSecrets(vars, m)
	if m["clash_secret"].Scalar != "userPickedValue" {
		t.Fatalf("resolved secret overwritten: %q", m["clash_secret"].Scalar)
	}
}

func TestVarDisplayTitle_precedence(t *testing.T) {
	if got := VarDisplayTitle(TemplateVar{Name: "x", Title: "T"}); got != "T" {
		t.Fatalf("title: %q", got)
	}
	if got := VarDisplayTitle(TemplateVar{Name: "n", Title: "  "}); got != "n" {
		t.Fatalf("whitespace title falls back to name: %q", got)
	}
	if got := VarDisplayTitle(TemplateVar{Name: "n"}); got != "n" {
		t.Fatalf("name: %q", got)
	}
}

func TestVarDisplayTooltip(t *testing.T) {
	if got := VarDisplayTooltip(TemplateVar{Tooltip: "  hi  "}); got != "hi" {
		t.Fatalf("trim: %q", got)
	}
	if got := VarDisplayTooltip(TemplateVar{}); got != "" {
		t.Fatalf("empty: %q", got)
	}
}

func TestGenerateSecretDeterministic(t *testing.T) {
	old := SecretReader
	defer func() { SecretReader = old }()
	SecretReader = zeroReader{}
	s, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	if s != "AAAAAAAAAAAAAAAA" {
		t.Fatalf("got %q", s)
	}
}
