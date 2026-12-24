package aichat

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	// readsAtOnce — reads of a batch that run at the same time.
	readsAtOnce = 8
	// readsPerCore — the same for one machine, this computer included. The core
	// takes four checks of an address at once and answers "busy" to the next
	// one: a place is left for the person.
	readsPerCore = 3
)

// Kinds of reads that may run next to others of the same kind. A check leaves
// traces in the logs, connections and counters of the core, so what only looks
// waits for the checks before it, as it did when the calls went one by one.
const (
	readAlone = iota
	readLooks
	readChecks
)

func readKind(c Call) int {
	path := strings.TrimSuffix(c.path(), "/")
	switch {
	case c.class != ClassRead:
		return readAlone
	case c.Method == http.MethodGet:
		// The list of what the launcher is doing now: neighbours would be in it.
		if path == "/debug/goroutines" {
			return readAlone
		}
		return readLooks
	case strings.HasSuffix(path, "/assistant/check-exit"),
		strings.HasSuffix(path, "/assistant/check-url"),
		strings.HasSuffix(path, "/proxies/delay"):
		return readChecks
	}
	// Measuring all the nodes loads the line by itself, and a probe of a chain
	// compares its hops with each other: a neighbour would spoil the numbers.
	return readAlone
}

// together — how many calls from the first one may run at the same time.
func together(calls []Call) int {
	kind := readKind(calls[0])
	n := 1
	for kind != readAlone && n < len(calls) && readKind(calls[n]) == kind {
		n++
	}
	return n
}

// coreOf — whose core serves the call: the id of a machine, "" — this computer.
func coreOf(c Call) string {
	if s := segments(c.path()); len(s) > 2 && s[0] == "remote" && s[1] == "machines" {
		return s[2]
	}
	return ""
}

// runTogether executes reads at the same time and gives the results in the order
// of the calls, each as soon as those before it are ready. true — the batch
// stops here: as when the calls go one by one, nothing after a failed read of an
// approved batch counts as done. After Stop a read that has run is given as it is,
// even behind one that did not begin.
func (r *batchRunner) runTogether(calls []Call, consent kindSet, approved bool, stop func() bool, put func(CallResult)) bool {
	type answered struct {
		callAnswer
		ready *CallResult // refused or not run
	}
	answers := make([]chan answered, len(calls))
	queues := map[string][]int{}
	for i, c := range calls {
		answers[i] = make(chan answered, 1)
		queues[coreOf(c)] = append(queues[coreOf(c)], i)
	}
	var failed atomic.Bool
	places := make(chan struct{}, readsAtOnce)
	var workers sync.WaitGroup
	for _, queue := range queues {
		next := make(chan int, len(queue))
		for _, i := range queue {
			next <- i
		}
		close(next)
		for n := 0; n < readsPerCore && n < len(queue); n++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				for i := range next {
					places <- struct{}{}
					var a answered
					// The results are given in order: after a failure only the calls
					// behind it are left.
					if failed.Load() || stop() {
						a.ready = &skippedResult
					} else if refusal, refused := r.refusal(calls[i], consent, approved); refused {
						a.ready = &refusal
					} else {
						a.callAnswer = r.answer(calls[i], approved)
					}
					<-places
					answers[i] <- a
				}
			}()
		}
	}
	// Nothing of the batch goes on after it.
	defer workers.Wait()
	cut := false // by Stop
	for i, c := range calls {
		if failed.Load() {
			put(skippedResult)
			continue
		}
		a := <-answers[i]
		var res CallResult
		if a.ready != nil {
			res = *a.ready
		} else {
			res = r.settle(c, a.callAnswer)
		}
		put(res)
		cut = cut || res.Skipped
		if approved && !res.Skipped && !res.OK() {
			failed.Store(true)
		}
	}
	return cut || failed.Load()
}
