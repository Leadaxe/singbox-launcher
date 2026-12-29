package services

import "sync"

// DeployStage — чем сейчас занят Deploy машины.
type DeployStage string

const (
	// DeployBuilding — собирается конфиг (обход авто-деплоя, кнопка Deploy).
	DeployBuilding DeployStage = "build"
	// DeployRuleSets — наборы правил машины обновляются у нас.
	DeployRuleSets DeployStage = "rule_sets"
	// DeploySending — наборы уходят на машину: Done-й из Total.
	DeploySending DeployStage = "send"
	// DeployApplying — машина проверяет конфиг и меняет ядро.
	DeployApplying DeployStage = "apply"
)

// DeployProgress — этап; Done и Total заполнены только у DeploySending.
type DeployProgress struct {
	Stage       DeployStage
	Done, Total int
}

var deployWatch = struct {
	sync.Mutex
	notify func(machineID string, p *DeployProgress)
	runs   map[string]int
}{runs: map[string]int{}}

// WatchDeploys назначает того, кто показывает ход Deploy: кто бы его ни начал —
// кнопка, обход авто-деплоя или Debug API. nil в p — на машину больше ничего не
// идёт. Зовётся из горутины Deploy.
func WatchDeploys(notify func(machineID string, p *DeployProgress)) {
	deployWatch.Lock()
	deployWatch.notify = notify
	deployWatch.Unlock()
}

// TrackDeploy начинает показ хода; step называет этап, end вызывают один раз.
// Два хода одной машины не гасят друг друга: конец виден после последнего.
func TrackDeploy(machineID string) (step func(DeployProgress), end func()) {
	deployWatch.Lock()
	deployWatch.runs[machineID]++
	deployWatch.Unlock()
	tell := func(p *DeployProgress) {
		deployWatch.Lock()
		notify := deployWatch.notify
		deployWatch.Unlock()
		if notify != nil {
			notify(machineID, p)
		}
	}
	return func(p DeployProgress) { tell(&p) }, func() {
		deployWatch.Lock()
		deployWatch.runs[machineID]--
		last := deployWatch.runs[machineID] <= 0
		if last {
			delete(deployWatch.runs, machineID)
		}
		deployWatch.Unlock()
		if last {
			tell(nil)
		}
	}
}
