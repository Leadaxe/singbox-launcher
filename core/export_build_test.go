package core

import (
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// BuildSavedState — config.json, который лаунчер соберёт из файла состояния; для
// тестов пакета core_test.
func BuildSavedState(t *testing.T, path string, td *template.TemplateData) []byte {
	t.Helper()
	st, err := state.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
	nodes, _, err := buildSnapshotFromState(st, layout, nil, td)
	if err != nil {
		t.Fatal(err)
	}
	res, err := build.Build(stateBuildInputs(st, nodes, td, layout.Data))
	if err != nil {
		t.Fatal(err)
	}
	return res.ConfigJSON
}
