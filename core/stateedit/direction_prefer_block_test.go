package stateedit

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/state"
)

// prefer_block (контракт 1.1.282) переживает импорт копии, правку Направления —
// в том числе тело, прочитанное и присланное обратно, — и экспорт.
func TestPreferBlockSurvivesImportEditExport(t *testing.T) {
	st := &state.State{}
	b := &backup.Backup{
		LxBackup:   backup.FormatVersion,
		ExportedBy: backup.ExportedBy{App: backup.AppLxBox, Version: "2.27.5"},
		Directions: []backup.Direction{{Tag: "vpn-1", IncludeDirect: true, IncludeBlock: true, PreferBlock: true}},
	}
	if _, err := backup.Import(st, b, backup.ImportOptions{KnownOutbounds: []string{"direct-out", "block-out"}}); err != nil {
		t.Fatal(err)
	}
	_, body, err := GetDirection(st, nil, "vpn-1")
	if err != nil || !body.PreferBlock {
		t.Fatalf("после импорта: %+v, %v", body, err)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var f Fields
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	f["comment"] = json.RawMessage(`"моё"`)
	if _, err := PatchDirection(st, nil, "vpn-1", f); err != nil {
		t.Fatal(err)
	}
	if d := st.Directions[0]; !d.PreferBlock || d.Comment != "моё" {
		t.Fatalf("после правки: %+v", d)
	}
	if d := (DirectionForm{Tag: "vpn-1"}).Body(&st.Directions[0]); !d.PreferBlock {
		t.Fatalf("после Save окна: %+v", d)
	}
}
