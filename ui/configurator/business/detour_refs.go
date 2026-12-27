package business

import wizardmodels "singbox-launcher/ui/configurator/models"

// SourceDisplayName — как источник зовут пользователю (corestate.Source.DisplayName:
// то же имя в окнах, в Debug API и в отчёте сборки).
func SourceDisplayName(s wizardmodels.Source) string { return s.DisplayName() }
