package config

// clean_verdict_cache.go — память «тело чисто по реестру» (SPEC 197).
//
// Замороженное тело узла проверяется правилами реестра дважды на каждом
// круге: при загрузке состояния (пересчёт кодов чистых узлов — пустой
// список кодов omitempty стирает из файла, и узел снова «не считали») и при
// сборке (починки repairs). Вердикт зависит только от тела, вида входа,
// авторства и реестра, а реестр вшит в бинарь и в пределах процесса не
// меняется. На 6 тыс. узлов обе проверки стоили около 0,2 с на каждую
// пересборку.
//
// Запоминается ТОЛЬКО исход «ничего не нашли, тело остаётся байт в байт»:
// любой другой исход (коды, починка, отказ) считается заново, со своими
// записями в журнал. Ключ — sha256 от вида проверки и её входов; набор
// ограничен по размеру и при переполнении сбрасывается целиком.

import (
	"crypto/sha256"
	"sync"
)

const cleanVerdictMax = 50000

type cleanVerdictSet struct {
	mu sync.Mutex
	m  map[[sha256.Size]byte]struct{}
}

var cleanVerdicts = &cleanVerdictSet{m: map[[sha256.Size]byte]struct{}{}}

// cleanVerdictKey — ключ вердикта: вид проверки и её входы, разделённые
// нулевым байтом (в тексте JSON и в именах схем его не бывает).
func cleanVerdictKey(kind string, parts []string, body []byte) [sha256.Size]byte {
	h := sha256.New()
	h.Write([]byte(kind))
	for _, p := range parts {
		h.Write([]byte{0})
		h.Write([]byte(p))
	}
	h.Write([]byte{0})
	h.Write(body)
	var k [sha256.Size]byte
	copy(k[:], h.Sum(nil))
	return k
}

func (c *cleanVerdictSet) has(k [sha256.Size]byte) bool {
	c.mu.Lock()
	_, ok := c.m[k]
	c.mu.Unlock()
	return ok
}

func (c *cleanVerdictSet) add(k [sha256.Size]byte) {
	c.mu.Lock()
	if len(c.m) >= cleanVerdictMax {
		c.m = map[[sha256.Size]byte]struct{}{}
	}
	c.m[k] = struct{}{}
	c.mu.Unlock()
}

func boolKey(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
