package main

import "container/heap"
import "math/bits"

// PriorityQueue implements heap.Interface and holds States.
type PriorityQueue []*State

func (pq PriorityQueue) Len() int { return len(pq) }

func (pq PriorityQueue) Less(i, j int) bool {
    fi := (pq[i].CurrentTime - pq[i].JourneyStartTime) + pq[i].Heuristic
    fj := (pq[j].CurrentTime - pq[j].JourneyStartTime) + pq[j].Heuristic

    if fi != fj {
        return fi < fj
    }

    // prefer more terminus-stations visited
    biTerm := bits.OnesCount64(pq[i].TerminusMask)
    bjTerm := bits.OnesCount64(pq[j].TerminusMask)
    if biTerm != bjTerm {
        return biTerm > bjTerm
    }

    // then prefer more mandatory-stations visited
    biMand := bits.OnesCount64(pq[i].MandatoryMask)
    bjMand := bits.OnesCount64(pq[j].MandatoryMask)
    if biMand != bjMand {
        return biMand > bjMand
    }

    return pq[i].PathLength < pq[j].PathLength
}


func (pq PriorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].IndexInPQ = i
	pq[j].IndexInPQ = j
}

func (pq *PriorityQueue) Push(x any) {
	item := x.(*State)
	item.IndexInPQ = len(*pq)
	*pq = append(*pq, item)
}

func (pq *PriorityQueue) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil      // avoid memory leak
	item.IndexInPQ = -1 // for safety
	*pq = old[0 : n-1]
	return item
}

// Init initializes the priority queue.
func (pq *PriorityQueue) Init() {
	heap.Init(pq)
}