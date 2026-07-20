package main

import (
	"log"
	"testing"
)

func Test_frequencyMap(t *testing.T) {
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		data []byte
	}{
		// TODO: Add test cases.
		{
			name: "test one",
			data: []byte("aAabbcc"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fmap := frequencyMap(tt.data)
			log.Println(fmap)
		})
	}
}
