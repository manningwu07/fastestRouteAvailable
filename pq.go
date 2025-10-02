package main

import "container/heap"

type PriorityQueue []*State

func (pq PriorityQueue) Len() int { return len(pq) }
func (pq PriorityQueue) Less(i, j int) bool {
	return pq[i].GScore < pq[j].GScore
}
func (pq PriorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].Index = i
	pq[j].Index = j
}
func (pq *PriorityQueue) Push(x any) {
	it := x.(*State)
	it.Index = len(*pq)
	*pq = append(*pq, it)
}
func (pq *PriorityQueue) Pop() any {
	old := *pq
	n := len(old)
	it := old[n-1]
	old[n-1] = nil
	it.Index = -1
	*pq = old[:n-1]
	return it
}
func (pq *PriorityQueue) Init() { heap.Init(pq) }