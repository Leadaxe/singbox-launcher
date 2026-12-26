// File handshake_detour.go — строка «Handshake detour» окна сервера: через какой
// сервер (jump-сервер) открывается туннель WARP (контракт 1.1.261).
package business

import (
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// HandshakeRow — всё, что строке надо знать об узле окна.
type HandshakeRow struct {
	config.HandshakeVerdict
	// Core — версия ядра, которое исполнит конфиг; пусто — неизвестна.
	Core string
	// Machine — конфиг удалённой машины: ядро на ней меняет сам человек.
	Machine bool
	// Set — jump-сервер выбран; Target — его подпись.
	Set    bool
	Target string
	// Lost — выбранного в конфиге не будет: удалён, выключен, ведёт обратно или
	// напрямую.
	Lost bool

	Options  []string
	Selected string
	Choices  map[string]DetourChoice
}

// HandshakeRowOf — строка для узла окна. source — рабочая копия; folderID и rawTag —
// адрес узла в контейнере, у корневого узла folderID пуст.
func HandshakeRowOf(model *wizardmodels.WizardModel, source *corestate.Source, folderID, rawTag, noneLabel string) HandshakeRow {
	var row HandshakeRow
	if model == nil || source == nil {
		return row
	}
	if build.CoreVersionForTarget != nil {
		row.Core = strings.TrimSpace(build.CoreVersionForTarget(model.Target.Normalized()))
	}
	row.Machine = model.Target.IsRemote()
	detour := source.Detour != nil
	if folderID != "" && !detour {
		if f := findSourceByID(model, folderID); f != nil {
			detour = f.Detour != nil
		}
	}
	row.HandshakeVerdict = config.JudgeHandshake(source.Body, detour, row.Core)
	if !row.Applies {
		return row
	}
	h := detourHolder{cur: source.HandshakeDetour}
	if folderID != "" {
		h.selfFolderID, h.selfRawTag = folderID, rawTag
	} else {
		h.selfID = source.ID
	}
	row.Options, row.Selected, row.Choices = detourOptionsWithout(model, h, noneLabel, handshakeSkip(model))
	if source.HandshakeDetour != nil && strings.TrimSpace(source.HandshakeDetour.Tag) != "" {
		c := row.Choices[row.Selected]
		row.Set, row.Target, row.Lost = true, c.Label, c.Missing || c.Loop
	}
	return row
}

// handshakeSkip — корневые имена, которые jump-сервером не бывают: Направления и
// группы пресетов, откуда трафик может уйти напрямую или в блок.
func handshakeSkip(model *wizardmodels.WizardModel) map[string]bool {
	terminals := []string{wizardmodels.DefaultOutboundTag, wizardmodels.RejectActionName, "drop"}
	dirs := model.GlobalOutbounds
	if td := model.TemplateData; td != nil {
		terminals = append(terminals, td.SystemOutboundTags()...)
		dirs = build.ResolveDirections(dirs, td, model.Target)
		for i := range td.Presets {
			for _, o := range td.Presets[i].Outbounds {
				if o.Mode == "" || o.Mode == "add" {
					dirs = append(dirs, configtypes.Direction{Tag: o.Tag, AddOutbounds: o.AddOutbounds})
				}
			}
		}
	}
	for i := range model.Sources {
		s := &model.Sources[i]
		if s.Kind == wizardmodels.SourceKindServer && config.IsTerminalBody(s.Body) {
			terminals = append(terminals, s.NodeTagOrLabel())
		}
	}
	return config.DirectionsToTerminals(dirs, terminals)
}
