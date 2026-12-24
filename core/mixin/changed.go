// File changed.go — какие узлы миксины задели.
package mixin

// Result — итог применения к тексту собранного конфига.
type Result struct {
	JSON []byte
	// ChangedTags — теги outbounds и endpoints, чьё тело миксины добавили или
	// изменили: отказ ядра на таком узле — вина миксина, а не узла.
	ChangedTags map[string]bool
	// Tags — теги outbounds и endpoints после миксинов.
	Tags   map[string]bool
	Issues []Issue
}

// ApplyText применяет миксины к тексту конфига. Ошибка — текст не разобрался;
// отказы миксинов — в Result.Issues.
func ApplyText(text []byte, list []Mixin) (Result, error) {
	c, err := ParseConfig(text)
	if err != nil {
		return Result{}, err
	}
	before := c.clone()
	issues := c.Apply(list)
	out, err := c.JSON()
	if err != nil {
		return Result{}, err
	}
	return Result{JSON: out, ChangedTags: changedTags(before.root, c.root), Tags: c.OutboundTags(), Issues: issues}, nil
}

func changedTags(before, after *Object) map[string]bool {
	byTag := func(root *Object) map[string]*Object {
		out := map[string]*Object{}
		for _, key := range []string{"outbounds", "endpoints"} {
			l, ok := root.vals[key].(*List)
			if !ok {
				continue
			}
			for _, el := range l.Items {
				if o, ok := el.(*Object); ok {
					if tag, ok := o.vals["tag"].(string); ok {
						out[tag] = o
					}
				}
			}
		}
		return out
	}
	was := byTag(before)
	out := map[string]bool{}
	for tag, o := range byTag(after) {
		if old, ok := was[tag]; !ok || !equal(old, o) {
			out[tag] = true
		}
	}
	return out
}
