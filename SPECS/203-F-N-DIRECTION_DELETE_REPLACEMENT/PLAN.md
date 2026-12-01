# SPEC 203 — план

- `ui/configurator/business/direction_delete.go` — `DirectionDeleteImpactOf`
  (перечень без правки модели), `DirectionReplacementTargets`,
  `DefaultReplacementTarget`, `DeleteDirection` (удаление, перевод одиночных
  целей, снятие остальных ссылок). Одиночные цели — те же хелперы, что у
  переименования (`editDNSDetours`, `editDNSTemplateVarRefs`, `editNameList`,
  `editUserPatch`); узловые ссылки — `editNodeLinks`.
- `ui/configurator/outbounds_configurator/direction_delete_dialog.go` — окно.
- `configurator.go` — кнопка Del зовёт окно; прежнее информационное окно убрано,
  `ClearDirectionMemberLinks` больше не нужна и удалена.
- Тест данных: `TestDeleteDirectionSwitchesTargetsAndDropsLinks`.
- Группа: `RootNodeSingleTargets`, `RootNodeReplacementTargets`,
  `SwitchRootNodeSingleTargets` (до `ClearRootNodeRefs`); общий блок выбора
  `outbounds_configurator.NewSwitchTargetBlock` зовёт `tabs/source_tab.go`.
