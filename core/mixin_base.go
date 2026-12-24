// File mixin_base.go — конфиг до миксинов для предпросмотра в Debug API.
package core

import (
	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
)

// configBeforeMixins собирает в памяти конфиг этого компьютера без миксинов;
// ни файлов, ни отчёта сборки не трогает.
func (ac *AppController) configBeforeMixins(s *state.State) ([]byte, error) {
	layout := ac.FileService.Layout
	td, _, err := ac.loadTemplateForBuild(layout)
	if err != nil {
		return nil, err
	}
	nodes, _, err := buildSnapshotFromState(s, layout, nil, td)
	if err != nil {
		return nil, err
	}
	return build.BuildBeforeMixins(stateBuildInputs(s, nodes, td, layout.Data))
}
