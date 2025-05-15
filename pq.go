package main

import "container/heap"
import "math/bits"

// PriorityQueue implements heap.Interface and holds States.
type PriorityQueue []*State

func (pq PriorityQueue) Len() int { return len(pq) }

func (pq PriorityQueue) Less(i, j int) bool {
    // f(n) = g(n) + h(n)
    // Where g(n) is the journey time so far and h(n) is the heuristic
    
    // The total estimated cost for path i
    fi := (pq[i].CurrentTime - pq[i].JourneyStartTime) + pq[i].Heuristic
    
    // The total estimated cost for path j
    fj := (pq[j].CurrentTime - pq[j].JourneyStartTime) + pq[j].Heuristic
    
    if fi != fj {
        return fi < fj  // Prioritize paths with lower total estimated cost
    }
    
    // If estimated costs are equal, prefer paths that have visited more required stations
    bi := bits.OnesCount64(pq[i].VisitedMask & targetVisitedMask)
    bj := bits.OnesCount64(pq[j].VisitedMask & targetVisitedMask)
    
    if bi != bj {
        return bi > bj  // More visited stations is better
    }
    
    // If still tied, prefer paths with fewer segments
    return len(pq[i].Path) < len(pq[j].Path)
}


func (pq PriorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].IndexInPQ = i
	pq[j].IndexInPQ = j
}

func (pq *PriorityQueue) Push(x interface{}) {
	item := x.(*State)
	item.IndexInPQ = len(*pq)
	*pq = append(*pq, item)
}

func (pq *PriorityQueue) Pop() interface{} {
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