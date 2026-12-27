package template

import (
	"strconv"
	"strings"
)

// Правила строк вкладки Settings Конфигуратора: показана ли переменная,
// доступна ли она и годится ли значение. Общие у окна и у Debug API.

// AutoDetectInterfaceVar — переменная шаблона, несущая route.auto_detect_interface.
const AutoDetectInterfaceVar = "auto_detect_interface"

// SettingsVarVisible — рисует ли строку переменной вкладка Settings.
//
// isRemote — конфиг готовится для другой машины. От этого зависит, где
// показывать target-переменные: у удалённой машины есть своя вкладка Target,
// у локальной её нет вовсе, и раздача в LAN настраивается здесь.
func SettingsVarVisible(v TemplateVar, goos string, isRemote bool) bool {
	ui := strings.ToLower(strings.TrimSpace(v.WizardUI))
	// internal (TEMPLATE_LANG §2.1, SPEC 166) — переменная только для сборки,
	// строки в форме нет.
	if ui == "hidden" || ui == "fix" || ui == WizardUIInternal {
		return false
	}
	// SPEC 097: "target"-vars (gateway_mode и LAN-интерфейсы) рендерит вкладка
	// Target — но она есть только у удалённой машины. В локальном режиме
	// вкладки нет, и эти поля показываются здесь, иначе раздача в LAN стала бы
	// недоступна вовсе.
	//
	// Порядок при этом сохраняется: от gateway_mode зависят default_value
	// других полей, а дефолты резолвятся однопроходно сверху вниз — в шаблоне
	// эти переменные объявлены первыми, поэтому и в списке Settings они выше
	// зависимых.
	if ui == WizardUITarget && isRemote {
		return false
	}
	return VarAppliesOnGOOS(v.Platforms, goos)
}

// NoInboundConfigured — true, когда ни TUN, ни proxy-in на деле не включены
// (после умолчаний шаблона): ядро запустится, но трафика не примет.
func NoInboundConfigured(resolved map[string]ResolvedVar) bool {
	return resolved["tun"].Scalar != "true" && resolved["enable_proxy_in"].Scalar != "true"
}

// InterfacePickSuppressed — выбор интерфейса не имеет силы, потому что включено
// автоопределение.
//
// В sing-box route.auto_detect_interface ПЕРЕБИВАЕТ route.default_interface:
// при включённом автоопределении ядро молча игнорирует выбранное имя. Активный
// дропдаун в этот момент — обман: пользователь выбирает то, что ни на что не
// влияет, и потом ищет причину «настройка не применилась» в чём угодно, кроме
// галки выше.
//
// Проверка живёт в коде, а не только в гейте шаблона (`#enable`), намеренно:
// приоритет — свойство САМОГО ЯДРА, а не редактируемой пользователем разметки.
// Шаблон лежит на диске у пользователя, переживает обновления лаунчера и может
// быть отредактирован руками — приоритет ядра от этого не исчезнет. Гейту
// шаблона это не мешает: он вычисляется отдельно, и оба условия сводятся через
// «и» (см. InterfaceRowEnabled).
//
// Отсутствие переменной в шаблоне = автоопределения нет → не подавляем.
func InterfacePickSuppressed(resolved map[string]ResolvedVar) bool {
	return strings.EqualFold(strings.TrimSpace(resolved[AutoDetectInterfaceVar].Scalar), "true")
}

// InterfaceRowEnabled — доступна ли строка выбора аплинка: гейт шаблона И
// отсутствие подавления автоопределением.
func InterfaceRowEnabled(templateGate bool, resolved map[string]ResolvedVar) bool {
	return templateGate && !InterfacePickSuppressed(resolved)
}

// IntVarValueOK — годится ли значение переменной-числу: пусто допустимо (сборка
// возьмёт умолчание), иначе целое.
func IntVarValueOK(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return true
	}
	_, err := strconv.Atoi(s)
	return err == nil
}
