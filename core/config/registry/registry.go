// Package registry читает реестр контракта (contract/registry/*.json) и
// отдаёт его санитайзеру и эмиттеру узла в разрешённом виде: ссылки `ref`
// подставлены, `__dialer` влит плоско, вариантные транспорты собраны.
//
// Пакет — только загрузка и индексы: ни одного решения о значениях полей
// здесь нет, все решения лежат в JSON (SPEC 131 §4). Код не знает ни одной
// схемы по имени — имена приходят с диска.
//
// go1.20-совместимо (Win7-джоба собирает весь модуль тулчейном go1.20):
// без slices/maps/min/max/clear.
package registry

import (
	"sync"
)

// Registry — весь реестр в разрешённом виде.
type Registry struct {
	coreConfig map[string]CoreConfigField
	bodies     map[string]*BodySchema
	warnings   map[string]*WarningEntry
	limits     map[string]Limit
	lists      map[string][]string
	schemes    []string
	// singboxTypes — schema → тип узла в config.json ("ss" → "shadowsocks").
	// Тип пишет СБОРКА, а не тело (см. buildManagedKeys в nodeflow), поэтому
	// материализация тела берёт его отсюда, а не из входной карты: иначе
	// ручной JSON диктовал бы имя типа сам.
	singboxTypes map[string]string
	// internalTypes — типы, которые ядро создаёт себе само (`internal_types`).
	internalTypes map[string]bool
	// schemeByType — обратная карта для входа «ручной JSON-объект»: у него
	// схемы нет, есть только "type" тела.
	schemeByType map[string]string
	// kinds — схема → `kind` протокола (outbound | endpoint | group):
	// в какую секцию config.json эмитится узел.
	kinds map[string]string
	// sources — схема → входы, которыми узел приходит (`sources` файла
	// протокола). Схема без входа "singbox" узлом из чужого конфига не
	// становится, даже если её тип ядру известен.
	sources map[string][]string
	// ruleConds — таблица условий простого правила (rule_conditions.json,
	// контракт 1.1.179).
	ruleConds []RuleCondition
}

var (
	once   sync.Once
	cached *Registry
	cerr   error
)

// Get возвращает реестр из кэша, загружая его при первом обращении.
func Get() (*Registry, error) {
	once.Do(func() { cached, cerr = Load() })
	return cached, cerr
}

// MustGet — Get с паникой на ошибке: реестр вшит в бинарь, и его порча
// означает сломанную сборку, а не ситуацию рантайма.
func MustGet() *Registry {
	r, err := Get()
	if err != nil {
		panic("registry: " + err.Error())
	}
	return r
}
