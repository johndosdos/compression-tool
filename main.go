package main

import (
	"bufio"
	"bytes"
	"container/heap"
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"os"
)

type fileHeader struct {
	frequencies map[byte]uint64
	validBits   uint64
}

type huffNode struct {
	char      byte
	weight    uint64
	leftNode  *huffNode
	rightNode *huffNode
	seen      bool
}

func (hf *huffNode) isLeaf() bool {
	return hf.leftNode == nil && hf.rightNode == nil
}

type huffNodeHeap []*huffNode

func (h huffNodeHeap) Len() int { return len(h) }
func (h huffNodeHeap) Less(i, j int) bool {
	if h[i].weight != h[j].weight {
		return h[i].weight < h[j].weight
	}

	return h[i].char < h[j].char
}
func (h huffNodeHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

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

func buildCodewords(node *huffNode, prefix string, table map[byte]string) {
	if node.isLeaf() {
		table[node.char] = prefix
		return
	}

	buildCodewords(node.leftNode, prefix+"0", table)
	buildCodewords(node.rightNode, prefix+"1", table)
}

func buildTree(fmap map[byte]uint64) *huffNode {
	// Build the huffman coding tree.
	hnHeap := make(huffNodeHeap, 0, len(fmap))

	// We're creating leaf nodes here.
	for char, freq := range fmap {
		hnHeap = append(hnHeap, &huffNode{
			char:   char,
			weight: freq,
		})
	}

	heap.Init(&hnHeap)

	for hnHeap.Len() > 1 {
		node1 := heap.Pop(&hnHeap).(*huffNode)
		node2 := heap.Pop(&hnHeap).(*huffNode)

		newNode := &huffNode{
			char:      min(node1.char, node2.char),
			weight:    node1.weight + node2.weight,
			leftNode:  node1,
			rightNode: node2,
		}

		heap.Push(&hnHeap, newNode)
	}

	return hnHeap[0]
}

func compress(args []string) error {
	fs := flag.NewFlagSet("compress", flag.ExitOnError)
	file := fs.String("file", "", "File to compress")
	out := fs.String("out", "", "Output file location")

	// Skip checking for parse errors. If the Flag Set error handling is
	// flag.ExitOnError, it will not return the parse error. Inspect the
	// Parse method.
	fs.Parse(args)
	if *file == "" {
		fmt.Fprintf(os.Stderr, "compress: -file is required")
		os.Exit(1)
	}

	if *out == "" {
		fmt.Fprintf(os.Stderr, "compress: -out is required")
		os.Exit(1)
	}

	// Create the output file.
	outFile, err := os.Create(*out)
	if err != nil {
		return fmt.Errorf("file creation error: %w", err)
	}
	defer outFile.Close()

	// Open the file.
	text, err := os.ReadFile(*file)
	if err != nil {
		log.Printf("ERROR: file not read: %v", err)
		os.Exit(1)
	}
	// When the text has no contents, do not proceed.
	if len(text) == 0 {
		log.Println("INFO: file has 0 contents")
		os.Exit(1)
	}

	// Create the frequency map for each letter in the text file.
	fmap := make(map[byte]uint64)

	for _, char := range text {
		fmap[char]++
	}

	// Build the Huffman coding tree.
	root := buildTree(fmap)

	// Traverse the tree using DFS and create the codewords table.
	codewords := make(map[byte]string)
	buildCodewords(root, "", codewords)

	// Compress the data. Using the codeLen map, we're going to do some bit packing.
	var compressed []byte
	var packed byte
	var bitsInPacked uint64
	var validBits uint64

	for _, char := range text {
		for _, bit := range codewords[char] {
			// Every char corresponds to a code. For each bit (1) in the code, bit
			// shift by 1 to the left. If the 'bit' is 1, we're gonna do an OR
			// operation to packed.
			packed <<= 1

			// Example:
			// packed = 0000
			// bit	  =    1
			// packed << 1 = 0000. Nothing happens because 0 shifted to the left is
			// 	still 0. When the next bit is 1, then we do an OR operation to append
			//	1.
			//
			// packed | 1  = 0001
			//
			// When we do packed << 1 again, packed becomes 0010.
			if bit == '1' {
				packed |= 1
			}

			bitsInPacked++
			validBits++

			if bitsInPacked == 8 {
				compressed = append(compressed, packed)
				packed = 0
				bitsInPacked = 0
			}
		}
	}

	// After compressing the entire data, shift the entire bits to the left.
	// Say packed = 00001100 at the end of the loop.
	// packed = packed << (8 - bitsInPacked)
	// packed == 11000000
	if bitsInPacked > 0 {
		packed <<= 8 - bitsInPacked
		compressed = append(compressed, packed)
	}

	// Add a header to the compressed data. This header contains the information
	// on how to properly decompress the data.
	//
	// We could use the frequency table made earlier and make that as our header.
	// We'll let the decoder rebuild the huffman tree and decode the serialized
	// data.
	//
	// The idea for the header is <no. of entries><freq table>
	// 	<valid compressed bit count><compressed data><padding>.
	//
	// The decoder would then read n number of bytes (entries) starting at 1 to gather
	// the frequency table for rebuilding the tree.
	//
	// Enocde the sizes with a fixed-sized int types.
	// - uint16 for no. of map entries
	// - uint8 for chars
	// - uint32 or uint64 for frequency count and valid bit count
	//
	// Never use 'int' because the size of 'int' depends on the OS architecture.
	// 32 bits for 32-bit systems and 64 bits for 64-bit systems.
	buf := bufio.NewWriter(outFile)
	defer buf.Flush()

	fh := fileHeader{
		frequencies: fmap,
		validBits:   validBits,
	}

	numEntries := uint8(len(fh.frequencies))
	err = binary.Write(buf, binary.BigEndian, numEntries)
	if err != nil {
		return fmt.Errorf("map entries: %w", err)
	}

	for char, freq := range fh.frequencies {
		err = binary.Write(buf, binary.BigEndian, uint8(char))
		if err != nil {
			return fmt.Errorf("character: %w", err)
		}

		err = binary.Write(buf, binary.BigEndian, uint64(freq))
		if err != nil {
			return fmt.Errorf("frequency count: %w", err)
		}
	}

	err = binary.Write(buf, binary.BigEndian, uint64(fh.validBits))
	if err != nil {
		return fmt.Errorf("compressed data bit count: %w", err)
	}

	err = binary.Write(buf, binary.BigEndian, compressed)
	if err != nil {
		return fmt.Errorf("compressed data: %w", err)
	}

	return nil
}

func decompress(args []string) error {
	fs := flag.NewFlagSet("decompress", flag.ExitOnError)
	file := fs.String("file", "", "File to decompress")
	out := fs.String("out", "", "Output file location")

	fs.Parse(args)
	if *file == "" {
		fmt.Fprintf(os.Stderr, "decompress: -file is required")
		os.Exit(1)
	}

	if *out == "" {
		fmt.Fprintf(os.Stderr, "decompress: -out is required")
		os.Exit(1)
	}

	inFile, err := os.Open(*file)
	if err != nil {
		log.Printf("file open error: %v", err)
		os.Exit(1)
	}
	defer inFile.Close()

	// Try not to read the entire contents into memory.
	reader := bufio.NewReader(inFile)

	// 1. Number of entries in our symbol count map
	var numEntries uint8

	err = binary.Read(reader, binary.BigEndian, &numEntries)
	if err != nil {
		return fmt.Errorf("reading header - symbol count: %w", err)
	}

	// 2. Recreate our file header, symbol count map and valid compressed bits
	fmap := make(map[byte]uint64)

	for range numEntries {
		var symbol uint8
		var frequency uint64

		err = binary.Read(reader, binary.BigEndian, &symbol)
		if err != nil {
			return fmt.Errorf("reading header - symbol: %w", err)
		}

		err = binary.Read(reader, binary.BigEndian, &frequency)
		if err != nil {
			return fmt.Errorf("reading header - symbol frequency: %w", err)
		}

		fmap[symbol] = frequency
	}

	var validBits uint64

	err = binary.Read(reader, binary.BigEndian, &validBits)
	if err != nil {
		return fmt.Errorf("reading header - valid compressed bits: %w", err)
	}

	fh := fileHeader{
		frequencies: fmap,
		validBits:   validBits,
	}

	// 3. Rebuild the Huffman Tree
	root := buildTree(fh.frequencies)

	// 4. Decompress the data, traverse the tree, and decode each incoming bit into a buffer.
	// Flush the buffer to at the end
	payloadSize := fh.validBits / 8
	if fh.validBits%8 != 0 {
		payloadSize++
	}

	compressed := make([]byte, payloadSize)

	err = binary.Read(reader, binary.BigEndian, &compressed)
	if err != nil {
		return fmt.Errorf("reading header -  decompressed data: %w", err)
	}

	// 4.a We need to unpack the packed bits to recreate the codewords
	var buf bytes.Buffer
	var processedBits int

	node := root
	if node.isLeaf() {
		for range node.weight {
			buf.WriteByte(node.char)
		}
	}

	for _, packedByte := range compressed {
		for bitPosition := 7; bitPosition >= 0; bitPosition-- {
			if processedBits == int(fh.validBits) {
				break
			}

			bit := (packedByte >> bitPosition) & 1

			if bit == 1 {
				node = node.rightNode
			} else {
				node = node.leftNode
			}

			processedBits++

			if node.isLeaf() {
				buf.WriteByte(node.char)
				node = root
			}
		}
	}

	// 5. Write the decompressed data to the given output path
	outFile, err := os.Create(*out)
	if err != nil {
		return fmt.Errorf("file creation error: %w", err)
	}
	defer outFile.Close()

	_, err = buf.WriteTo(outFile)
	if err != nil {
		return fmt.Errorf("error writing to output: %w", err)
	}

	return nil
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	if len(os.Args) < 2 {
		fmt.Println("expected 'compress' or 'decompress' subcommands")
		os.Exit(1)
	}

	switch os.Args[1] {
	case "compress":
		err := compress(os.Args[2:])
		if err != nil {
			log.Printf("compression error: %v", err)
			os.Exit(1)
		}
		log.Println("########### COMPRESSION SUCCESS ###########")

	case "decompress":
		err := decompress(os.Args[2:])
		if err != nil {
			log.Printf("decompression error: %v", err)
			os.Exit(1)
		}
		log.Println("########### DECOMPRESSION SUCCESS ###########")

	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %q\n", os.Args[1])
		os.Exit(1)
	}
}
