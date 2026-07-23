package main

import (
	"container/heap"
	"log"
	"os"
	"unicode"
)

type huffNode struct {
	char      rune
	weight    int
	leftNode  *huffNode
	rightNode *huffNode
	seen      bool
}

func (hf *huffNode) isLeaf() bool {
	return hf.leftNode == nil && hf.rightNode == nil
}

type huffNodeHeap []*huffNode

func (h huffNodeHeap) Len() int           { return len(h) }
func (h huffNodeHeap) Less(i, j int) bool { return h[i].weight < h[j].weight }
func (h huffNodeHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }

func (h *huffNodeHeap) Push(x any) {
	*h = append(*h, x.(*huffNode))
}

func (h *huffNodeHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[0 : n-1]

	return x
}

func dfsTree(node *huffNode, prefix string, table map[rune]string) {
	if node.isLeaf() {
		table[node.char] = prefix
		return
	}

	dfsTree(node.leftNode, prefix+"0", table)
	dfsTree(node.rightNode, prefix+"1", table)
}

func main() {
	text, err := os.ReadFile("references/test.txt")
	if err != nil {
		log.Printf("ERROR: file not read: %v", err)
		os.Exit(1)
	}

	// Create the frequency map for each letter in the text file.
	fmap := make(map[byte]int)

	for _, char := range text {
		if unicode.IsLetter(rune(char)) {
			fmap[char]++
		}
	}

	// Build the huffman coding tree.
	hnHeap := make(huffNodeHeap, 0, len(fmap))

	for k, v := range fmap {
		hnHeap = append(hnHeap, &huffNode{
			char:   rune(k),
			weight: v,
		})
	}

	heap.Init(&hnHeap)

	for hnHeap.Len() > 1 {
		node1 := heap.Pop(&hnHeap).(*huffNode)
		node2 := heap.Pop(&hnHeap).(*huffNode)

		newNode := &huffNode{
			char:      node1.char + node2.char,
			weight:    node1.weight + node2.weight,
			leftNode:  node1,
			rightNode: node2,
		}

		heap.Push(&hnHeap, newNode)
	}

	// Traverse the tree using DFS.
	prefixTable := make(map[rune]string)

	dfsTree(hnHeap[0], "", prefixTable)

	log.Printf("%+v", prefixTable)
}
