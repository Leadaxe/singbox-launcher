package core

// Сборка из состояния — для тестов снаружи пакета: тем, что зовут код
// Конфигуратора, внутри него нельзя (business импортирует core).
var (
	BuildSnapshotFromState = buildSnapshotFromState
	StateBuildInputs       = stateBuildInputs
)
