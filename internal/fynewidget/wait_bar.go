package fynewidget

import "fyne.io/fyne/v2/widget"

// StopWaitBar останавливает полосу ожидания и прячет её. Одного Stop мало: у
// полосы, которую ещё не рисовали, Fyne заводит рисунок прямо в Stop, а новый
// рисунок сам запускает движение. Скрытая полоса двигалась бы дальше, и окно
// перерисовывалось бы десятки раз в секунду.
func StopWaitBar(bar *widget.ProgressBarInfinite) {
	for i := 0; i < 2 && bar.Running(); i++ {
		bar.Stop()
	}
	bar.Hide()
}
