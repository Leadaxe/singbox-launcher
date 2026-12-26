package fynewidget

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// StopWaitBar останавливает полосу ожидания и прячет её. Одного Stop мало: у
// полосы, которую ещё не рисовали, Fyne заводит рисунок прямо в Stop, а новый
// рисунок сам запускает движение. Скрытая полоса двигалась бы дальше, и окно
// перерисовывалось бы десятки раз в секунду.
func StopWaitBar(bar *widget.ProgressBarInfinite) {
	haltWaitBar(bar)
	bar.Hide()
}

func haltWaitBar(bar *widget.ProgressBarInfinite) {
	for i := 0; i < 2 && bar.Running(); i++ {
		bar.Stop()
	}
}

// ClearBox убирает содержимое box; полоса ожидания в нём сначала
// останавливается: снятая с экрана, она двигалась бы ещё около минуты.
func ClearBox(box *fyne.Container) {
	for _, o := range box.Objects {
		if bar, ok := o.(*widget.ProgressBarInfinite); ok {
			StopWaitBar(bar)
		}
	}
	box.RemoveAll()
}
