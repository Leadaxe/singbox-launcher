package nodeflow

import "testing"

// Порядок версий ядра (контракт 1.1.261): номер rc — число, выпуск новее своих
// rc, сборка после rc.9 (git describe) не новее rc.9.
func TestCoreVersionOrder(t *testing.T) {
	order := [][]string{
		{"1.14.10-lx.60"},
		{"1.15.0-lx.1-rc.9", "1.15.0-lx.1-rc.9-55-g3b33ace3b"},
		{"1.15.0-lx.1-rc.10"},
		{"1.15.0-lx.1-rc.11", "v1.15.0-lx.1-rc11"},
		{"1.15.0-lx.1", "1.15.0-lx.1-dev"},
		{"1.15.0-lx.2-rc.1"},
	}
	for i, same := range order {
		for j, other := range order {
			for _, a := range same {
				for _, b := range other {
					if got := CoreAtLeast(a, b); got != (i >= j) {
						t.Errorf("CoreAtLeast(%q, %q) = %v", a, b, got)
					}
				}
			}
		}
	}
}
