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

    // If estimated costs are equal, prefer paths that have visited more required stations.
    // pq[x].VisitedMask is now the compact mask. bits.OnesCount64 directly gives the
    // number of visited required stations.
    bi := bits.OnesCount64(pq[i].VisitedMask)
    bj := bits.OnesCount64(pq[j].VisitedMask)

    if bi != bj {
        return bi > bj // More visited required stations is better
    }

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