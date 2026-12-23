package state

// PromoteDNSScalars переносит скаляры секции DNS (final, strategy,
// default_domain_resolver) в одноимённые переменные, которых в состоянии нет.
// Сборка и окно читают переменные, а бэкап и старые файлы могут нести только
// поле секции: без переноса выбор терялся. Записанная переменная, в том числе
// пустая, важнее поля.
func PromoteDNSScalars(s *State) {
	if s == nil {
		return
	}
	have := make(map[string]bool, len(s.Vars))
	for _, v := range s.Vars {
		have[v.Name] = true
	}
	for _, sc := range []SettingVar{
		{Name: dnsFinalVar, Value: s.DNS.Final},
		{Name: varDNSStrategy, Value: s.DNS.Strategy},
		{Name: dnsResolverVar, Value: s.DNS.DefaultDomainResolver},
	} {
		if sc.Value != "" && !have[sc.Name] {
			s.Vars = append(s.Vars, sc)
		}
	}
}
