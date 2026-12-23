// Package backup: directions.go — перенос Направлений между приложениями
// (SPEC 104, схема бэкапа v1.1).
//
// Зачем это здесь. До v1.1 правило, ссылавшееся на `vpn-3` с телефона,
// приезжало на десктоп в никуда: тега не существовало, и правило
// импортировалось выключенным (BACKUP.md §3). Правило при этом было
// осмысленным — не хватало только цели. Теперь цели едут вместе с
// правилами, отсутствующие создаются, и правило приходит рабочим.
//
// Переносится КАНОНИЧЕСКАЯ форма (contract/schema/direction.schema.json), а
// не внутренняя структура: у платформ они разные. Отбор узлов едет ТЕЛОМ
// регулярки — язык паттернов у сторон различается, а тело одинаково.
package backup

import (
	"strings"

	"singbox-launcher/core/config/configtypes"
)

// defaultBlockTag — тег блокировки лаунчера, когда вызывающий шаблонного не
// передал (тот же, что template.DefaultDirectionBlockTag).
const defaultBlockTag = "block-out"

// defaultDirectTag — прямой канал лаунчера: служебный outbound шаблона,
// объявленное корневое имя даже без шаблона (NODE_LINK.md §8).
const defaultDirectTag = "direct-out"

// resolvedDirectionsByTag — слитый вид Направлений по тегу; первая запись с
// тегом побеждает, как и в сборке.
func resolvedDirectionsByTag(list []configtypes.Direction) map[string]configtypes.Direction {
	if len(list) == 0 {
		return nil
	}
	out := make(map[string]configtypes.Direction, len(list))
	for _, d := range list {
		if d.Tag == "" {
			continue
		}
		if _, dup := out[d.Tag]; !dup {
			out[d.Tag] = d
		}
	}
	return out
}

// exportDirection переводит Направление в каноническую форму.
//
// d — тело ПОСЛЕ слияния: ссылочные записи (ref != "") экспортируются
// MERGED-телом, потому что принимающая сторона не знает ни нашего шаблона,
// ни наших пресетов, и тонкая ссылка приехала бы туда пустой оболочкой.
// Слияние делает вызывающий Export10 (ExportOptions.Directions).
//
// blockTag — тег блокировки шаблона: `include_block` ставится по тому же
// тегу, по которому форма Направления показывает галку блокировки.
//
// directionTags — теги Направлений экспортируемого состояния. В `include`
// едут ТОЛЬКО они (NODE_LINK.md §8, BACKUP.md §2): у LxBox там теги
// Направлений, и чужую строку он хранит мёртвым грузом с предупреждением на
// каждой сборке. Остальные опции — теги свёрток, их `-auto`, служебные теги
// шаблона и пресетов, узлы старых состояний — вторым возвратом: это настройки
// этой машины, которым в общем формате дома нет, и вызывающий называет их
// предупреждением backup_local_only_dropped.
func exportDirection(d configtypes.Direction, blockTag string, directionTags map[string]bool) (Direction, []string) {
	body, invert := configtypes.DirectionFilterTag(d.Filters)
	defBody, _ := configtypes.DirectionFilterTag(d.PreferredDefault)

	out := Direction{
		Tag:     d.Tag,
		Filter:  body,
		Invert:  invert,
		Default: defBody,
	}
	if d.Disabled {
		disabled := false
		out.Enabled = &disabled
	}
	if v, ok := d.Options["interrupt_exist_connections"].(bool); ok {
		out.InterruptExistConnections = &v
	}

	// Служебные опции переезжают признаками, теги Направлений — списком.
	// Тег блокировки/прямого соединения у сторон свой, и переносить его
	// буквально значило бы сослаться на чужое имя.
	var localOnly []string
	for _, tag := range d.AddOutbounds {
		switch {
		case tag == "direct-out" || tag == "direct":
			out.IncludeDirect = true
		case tag == blockTag || tag == "block":
			out.IncludeBlock = true
		case directionTags[strings.TrimSpace(tag)]:
			out.Include = append(out.Include, tag)
		case strings.TrimSpace(tag) != "":
			localOnly = append(localOnly, tag)
		}
	}

	if d.Auto != nil {
		out.Auto = &DirectionAuto{
			Mode:                      d.Auto.Mode,
			URL:                       d.Auto.URL,
			Interval:                  d.Auto.Interval,
			Tolerance:                 templateIntToBackup(d.Auto.Tolerance),
			IdleTimeout:               d.Auto.IdleTimeout,
			InterruptExistConnections: d.Auto.InterruptExistConnections,
			Pool:                      d.Auto.Pool,
			PoolTolerance:             templateIntToBackup(d.Auto.PoolTolerance),
			StickyHash:                d.Auto.StickyHash,
		}
	}
	return out, localOnly
}

// importDirection переводит каноническую форму во внутреннюю.
//
// blockTag — тег блокировки ПРИНИМАЮЩЕГО шаблона (ImportOptions.BlockTag):
// `include_block` — признак, а не имя, и превращается в тот тег, которым
// блокировку называет эта машина. `include` едет как есть; строки, которые
// здесь не объявленные корневые имена, отсеивает Import
// (filterImportedDirectionOptions) — только там виден весь результат слияния.
//
// Запись файла без единого поля значит «все узлы, без включений», и это
// отмечается (MarkOwnBody): включённый пресет с тем же тегом иначе принял бы её
// за одно имя. Старый файл лаунчера — исключение, см. importOldLauncherDirection.
func importDirection(in Direction, blockTag string) configtypes.Direction {
	d := importOldLauncherDirection(in, blockTag)
	d.MarkOwnBody()
	return d
}

// importOldLauncherDirection — то же для файла 0.x, записанного лаунчером. До
// v1.6.0 он писал Направление из шаблона или пресета одним тегом, поэтому запись
// без полей там — «не задано», и отметки она не получает.
func importOldLauncherDirection(in Direction, blockTag string) configtypes.Direction {
	d := configtypes.Direction{
		Tag:      in.Tag,
		Type:     "selector",
		Disabled: in.Enabled != nil && !*in.Enabled,
		Filters:  configtypes.SetDirectionFilterTag(nil, in.Filter, in.Invert),
	}
	d.PreferredDefault = configtypes.SetDirectionFilterTag(nil, in.Default, false)

	d.AddOutbounds = append(d.AddOutbounds, in.Include...)
	if in.IncludeDirect {
		d.AddOutbounds = append(d.AddOutbounds, "direct-out")
	}
	if in.IncludeBlock {
		if blockTag == "" {
			blockTag = defaultBlockTag
		}
		d.AddOutbounds = append(d.AddOutbounds, blockTag)
	}
	if in.InterruptExistConnections != nil {
		d.Options = map[string]interface{}{
			"interrupt_exist_connections": *in.InterruptExistConnections,
		}
	}
	if in.Auto != nil {
		d.Auto = &configtypes.DirectionAuto{
			Mode:                      in.Auto.Mode,
			URL:                       in.Auto.URL,
			Interval:                  in.Auto.Interval,
			Tolerance:                 configtypes.NewTemplateInt(in.Auto.Tolerance),
			IdleTimeout:               in.Auto.IdleTimeout,
			InterruptExistConnections: in.Auto.InterruptExistConnections,
			Pool:                      in.Auto.Pool,
			PoolTolerance:             configtypes.NewTemplateInt(in.Auto.PoolTolerance),
			StickyHash:                in.Auto.StickyHash,
		}
	}
	return d
}

// templateIntToBackup разворачивает значение в число для переноса.
//
// Ссылка на переменную шаблона ("@urltest_tolerance") в бэкап не едет: у
// принимающей стороны свой шаблон, и имя переменной там может не значить
// ничего. Ноль означает «не задано» — принимающая сторона возьмёт своё
// умолчание, что честнее подстановки чужого значения.
func templateIntToBackup(v *configtypes.TemplateInt) int {
	n, ok := v.Int()
	if !ok {
		return 0
	}
	return n
}
