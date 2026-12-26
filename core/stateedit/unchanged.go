package stateedit

// Прочитанное, присланное обратно: поле со значением, которое уже стоит, — не
// правка. Проверки судят только перемену, поэтому сохранённое раньше, что сегодня
// бы не приняли (сервер папки, показанной одной группой, старый адрес проверки),
// остальному в том же запросе не мешает.

import "encoding/json"

// changedOnly — f без полей, равных now; у полей-объектов из merged так же
// сравнивается каждый ключ. now — нынешние значения под именами полей.
func (f Fields) changedOnly(now any, merged ...string) Fields {
	have := jsonKeys(now)
	out := make(Fields, len(f))
	for name, raw := range f {
		cur, stands := have[name]
		if stands && SameJSON(raw, cur) {
			continue
		}
		for _, m := range merged {
			if m == name && stands {
				raw = changedKeys(raw, cur)
			}
		}
		if raw != nil {
			out[name] = raw
		}
	}
	return out
}

// changedKeys — объект sent без ключей, равных cur; nil — равны все. Смена mode
// меняет смысл остальных настроек автовыбора: тогда объект идёт целиком.
func changedKeys(sent, cur json.RawMessage) json.RawMessage {
	in, have := jsonKeys(sent), jsonKeys(cur)
	if in == nil || have == nil {
		return sent
	}
	if mode, ok := in["mode"]; ok && !SameJSON(mode, have["mode"]) {
		return sent
	}
	left := map[string]json.RawMessage{}
	for k, v := range in {
		was, stands := have[k]
		if stands && SameJSON(v, was) {
			continue
		}
		if k == "auto" && stands {
			if v = changedKeys(v, was); v == nil {
				continue
			}
		}
		left[k] = v
	}
	if len(left) == 0 {
		return nil
	}
	raw, err := json.Marshal(left)
	if err != nil {
		return sent
	}
	return raw
}

// jsonKeys — ключи объекта v; nil — это не объект.
func jsonKeys(v any) map[string]json.RawMessage {
	raw, ok := v.(json.RawMessage)
	if !ok {
		var err error
		if raw, err = json.Marshal(v); err != nil {
			return nil
		}
	}
	var out map[string]json.RawMessage
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}
