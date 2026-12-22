package build

import (
	"encoding/json"
	"strings"

	"singbox-launcher/internal/srstag"
)

// RouteConfig — clean-input для MergeRouteSection.
type RouteConfig struct {
	// FinalOutbound — итоговый default outbound для route.final.
	FinalOutbound string
	// DefaultDomainResolver — переопределяет тег route.default_domain_resolver
	// (у объектной формы — поле server, прочие поля шаблона остаются).
	// Игнорируется, если OmitDefaultDomainResolver=true.
	DefaultDomainResolver string
	// OmitDefaultDomainResolver — true → ключ default_domain_resolver удаляется
	// из секции (даже если был в шаблоне).
	OmitDefaultDomainResolver bool
	// SwitchedOff — SwitchedOffDirections профиля: причина, по которой цели
	// route.final в конфиге нет.
	SwitchedOff map[string]bool
}

// MergeRouteSection накладывает на шаблонную секцию route то, что задаёт
// вызывающий: route.final и .default_domain_resolver. Остальные ключи шаблона,
// в том числе его rules и rule_set, остаются как есть; правила состояния и
// пресетов дописывает mergePresetsIntoRouteNamed.
func MergeRouteSection(raw json.RawMessage, cfg RouteConfig) (json.RawMessage, error) {
	var route map[string]interface{}
	if err := json.Unmarshal(raw, &route); err != nil {
		return nil, err
	}

	if cfg.FinalOutbound != "" {
		route["final"] = cfg.FinalOutbound
	}

	if cfg.OmitDefaultDomainResolver {
		delete(route, "default_domain_resolver")
	} else if s := strings.TrimSpace(cfg.DefaultDomainResolver); s != "" {
		// Объектная форма шаблона ({server, disable_optimistic_cache, …},
		// SPEC 166 волна 3) сохраняется: меняется только server.
		_, isObject := resolverTarget(route["default_domain_resolver"])
		setResolverTarget(route, "default_domain_resolver", s, isObject)
	}

	return json.Marshal(route)
}

// ResourceNameForSRS — имя, под которым rule-set с тегом tag живёт в
// ресурс-сторе удалённой машины (SPEC 063).
//
// Единственное место, где это имя образуется: генерация подставляет его в
// rule_set[].path, а Deploy — в PUT /admin/resources/{name}. Разъедься они —
// конфиг ссылался бы на файл, которого в сторе нет, и ядро не поднялось бы.
//
// Тег уже content-addressed (SRSTagFromURL), поэтому имя стабильно и
// безопасно как базовое: без разделителей пути и без «..».
func ResourceNameForSRS(tag string) string { return srstag.FileName(tag) }

// shallowCopyStringMap — поверхностная копия map[string]interface{}.
// Достаточно, когда правятся только верхнеуровневые ключи.
func shallowCopyStringMap(src map[string]interface{}) map[string]interface{} {
	if src == nil {
		return nil
	}
	dst := make(map[string]interface{}, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
