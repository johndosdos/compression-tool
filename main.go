package main

import (
	"log"
	"os"
	"unicode"
)

func main() {
	text, err := os.ReadFile("references/test.txt")
	if err != nil {
		log.Printf("ERROR: file not read: %v", err)
		os.Exit(1)
	}

	frequencyMap(text)
}

func frequencyMap(data []byte) map[string]int {
	freq := make(map[string]int)

	for _, char := range data {
		if unicode.IsLetter(rune(char)) {
			freq[string(char)]++
		}
	}

	return freq
}
