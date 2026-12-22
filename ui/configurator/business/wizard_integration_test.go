package business

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/services"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// stubLocalSRSForRules pre-creates empty bin/rule-sets/<tag>.srs stub files
// for every remote rule_set tag referenced by enabled custom_rules. Required
// because build pipeline now requires local files (SPEC 045 hardening, was
// silent fallback to remote pre-v0.9.2 — restored from v0.8.x semantics).
//
// Test cleanup removes only the files this helper created; pre-existing
// fixtures stay untouched.
func stubLocalSRSForRules(t *testing.T, execDir string, rules []*wizardmodels.RuleState) {
	t.Helper()
	for _, r := range rules {
		if r == nil || !r.Enabled {
			continue
		}
		for _, rs := range r.Rule.RuleSets {
			var m map[string]interface{}
			if err := json.Unmarshal(rs, &m); err != nil {
				continue
			}
			if m["type"] != "remote" {
				continue
			}
			tag, _ := m["tag"].(string)
			if tag == "" {
				continue
			}
			path := services.RuleSRSPath(paths.DataDir(execDir), tag)
			if _, err := os.Stat(path); err == nil {
				continue // already present, leave alone
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("stubLocalSRSForRules: mkdir %s: %v", filepath.Dir(path), err)
			}
			if err := os.WriteFile(path, []byte{}, 0o644); err != nil {
				t.Fatalf("stubLocalSRSForRules: write %s: %v", path, err)
			}
			t.Cleanup(func() { _ = os.Remove(path) })
		}
	}
}

// TestDefaultWizardFlow_NextNextFinish simulates the most common user flow:
// open wizard -> click next-next-finish with default settings (no manual edits).
//
// It mirrors the actual wizard initialization and generation flow.
// The key requirement: generated config must be valid JSON.
func TestDefaultWizardFlow_NextNextFinish(t *testing.T) {
	execDir := findProjectRoot(t)

	// Load template (as wizard does on initialization)
	templateData, err := wizardtemplate.LoadTemplateData(paths.Layout{App: paths.AppDir(execDir), Data: paths.DataDir(execDir)})
	if err != nil {
		t.Fatalf("Failed to load template: %v", err)
	}
	if templateData == nil {
		t.Fatalf("Template data is nil")
	}

	// Initialize wizard model
	model := wizardmodels.NewWizardModel()
	model.TemplateData = templateData
	model.DataDir = paths.DataDir(execDir)

	// Emulate user entering subscription URL (Page 1 of wizard).
	// SPEC 117: гейт «нечего собирать» смотрит на canonical model.Sources —
	// подписка добавляется как источник (сборка превью её не скачивает).
	model.SourceURLs = "https://raw.githubusercontent.com/igareck/vpn-configs-for-russia/main/BLACK_VLESS_RUS.txt"
	model.Sources = append(model.Sources, wizardmodels.Source{
		ID:   "01TESTWIZARDFLOW000000000",
		Node: wizardmodels.Node{Kind: wizardmodels.SourceKindSubscription, Enabled: true},
		URL:  model.SourceURLs,
	})

	// SPEC 053 removed template.selectable_rules — wizard now opens with empty
	// CustomRules; user adds rules via +Add Rule / Library (presets). This test
	// covers the preview/save pipeline with whatever default model state the
	// template seeds (currently nothing; preset bundles add their own state.Rules).
	model.RulesLibraryMerged = true

	// Разбор узлов дал бы основное Направление; выбор пуст — ставится умолчание шаблона.
	model.GeneratedOutbounds = []string{`{"tag":"proxy-out","type":"selector","outbounds":["direct-out"]}`}
	EnsureFinalSelected(model)
	if model.SelectedFinalOutbound != "proxy-out" {
		t.Fatalf("умолчание Default direction: %q", model.SelectedFinalOutbound)
	}
	ApplyWizardDNSTemplate(model)
	ApplyDNSVarsFromSettingsToModel(model)

	// SPEC 045 hardening: build pipeline now requires local SRS files.
	// Stub them out so the test focuses on wizard model→config flow.
	stubLocalSRSForRules(t, execDir, model.CustomRules)

	// Generate preview config (page 3 of wizard)
	previewText, err := BuildRemoteConfig(model)
	if err != nil {
		t.Fatalf("Preview generation failed: %v", err)
	}

	// Preview must be valid JSONC (JSON with comments)
	if !jsonc.Valid([]byte(previewText)) {
		t.Errorf("Preview config is not valid JSONC (len=%d)", len(previewText))
		t.Logf("First 500 chars: %s", safeSubstring(previewText, 0, 500))
		t.Logf("Last 500 chars: %s", safeSubstring(previewText, len(previewText)-500, 500))
	}

	// Generate save config (final generation)
	saveText, err := BuildRemoteConfig(model)
	if err != nil {
		t.Fatalf("Save generation failed: %v", err)
	}

	// Saved config must be valid JSONC
	if !jsonc.Valid([]byte(saveText)) {
		t.Errorf("Saved config is not valid JSONC (len=%d)", len(saveText))
		t.Logf("First 500 chars: %s", safeSubstring(saveText, 0, 500))
		t.Logf("Last 500 chars: %s", safeSubstring(saveText, len(saveText)-500, 500))
	}

	t.Logf("✅ Default wizard flow completed successfully")
	t.Logf("   Preview config: %d bytes, valid JSONC", len(previewText))
	t.Logf("   Save config: %d bytes, valid JSONC", len(saveText))
}

// TestWizardFlowWithCustomRules tests wizard flow with custom rules added by user.
func TestWizardFlowWithCustomRules(t *testing.T) {
	execDir := findProjectRoot(t)

	templateData, err := wizardtemplate.LoadTemplateData(paths.Layout{App: paths.AppDir(execDir), Data: paths.DataDir(execDir)})
	if err != nil {
		t.Fatalf("Failed to load template: %v", err)
	}

	model := wizardmodels.NewWizardModel()
	model.TemplateData = templateData
	model.DataDir = paths.DataDir(execDir)

	// Emulate user entering subscription URL.
	// SPEC 117: canonical-источник для гейта «нечего собирать» (см. выше).
	model.SourceURLs = "https://raw.githubusercontent.com/igareck/vpn-configs-for-russia/main/BLACK_VLESS_RUS.txt"
	model.Sources = append(model.Sources, wizardmodels.Source{
		ID:   "01TESTWIZARDRULES00000000",
		Node: wizardmodels.Node{Kind: wizardmodels.SourceKindSubscription, Enabled: true},
		URL:  model.SourceURLs,
	})

	// SPEC 053 removed template.selectable_rules — wizard now opens with empty
	// CustomRules; user adds rules via +Add Rule / Library (presets). This test
	// covers the preview/save pipeline with whatever default model state the
	// template seeds (currently nothing; preset bundles add their own state.Rules).
	model.RulesLibraryMerged = true

	// Add custom rule (user action)
	customRule := &wizardmodels.RuleState{
		Rule: wizardtemplate.TemplateSelectableRule{
			Label:       "Custom Test Rule",
			Description: "Test custom rule",
			Rule: map[string]interface{}{
				"domain":   []interface{}{"example.com"},
				"outbound": "direct-out",
			},
			HasOutbound: true,
		},
		Enabled:          true,
		SelectedOutbound: "direct-out",
	}
	model.CustomRules = append(model.CustomRules, customRule)

	// Разбор узлов дал бы основное Направление; выбор пуст — ставится умолчание шаблона.
	model.GeneratedOutbounds = []string{`{"tag":"proxy-out","type":"selector","outbounds":["direct-out"]}`}
	EnsureFinalSelected(model)
	if model.SelectedFinalOutbound != "proxy-out" {
		t.Fatalf("умолчание Default direction: %q", model.SelectedFinalOutbound)
	}
	ApplyWizardDNSTemplate(model)

	// SPEC 045 hardening: build pipeline now requires local SRS files.
	stubLocalSRSForRules(t, execDir, model.CustomRules)

	// Generate config
	configText, err := BuildRemoteConfig(model)
	if err != nil {
		t.Fatalf("Config generation failed: %v", err)
	}

	// Config must be valid JSONC
	if !jsonc.Valid([]byte(configText)) {
		t.Fatalf("Config with custom rules is not valid JSONC")
	}

	// Verify custom rule is in the config
	if !strings.Contains(configText, "example.com") {
		t.Error("Custom rule is missing from generated config")
	}

	t.Logf("✅ Wizard flow with custom rules completed successfully")
}

// findProjectRoot walks up the directory tree to find project root.
// Returns path to directory containing go.mod and bin/wizard_template.json
func findProjectRoot(t *testing.T) string {
	t.Helper()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}

	// Walk up until we find bin/wizard_template.json and go.mod
	dir := wd
	for i := 0; i < 10; i++ {
		goModPath := filepath.Join(dir, "go.mod")
		templatePath := filepath.Join(dir, "bin", "wizard_template.json")

		if fileExists(goModPath) && fileExists(templatePath) {
			return dir
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	t.Fatalf("Project root not found from wd=%s (expected go.mod and bin/wizard_template.json)", wd)
	return ""
}

// fileExists checks if file exists
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// safeSubstring returns substring safely, handling out-of-bounds
func safeSubstring(text string, start, length int) string {
	if start < 0 {
		start = 0
	}
	if start >= len(text) {
		return ""
	}
	end := start + length
	if end > len(text) {
		end = len(text)
	}
	return text[start:end]
}
