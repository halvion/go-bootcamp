package combinations

import (
	"reflect"
	"testing"
)

func TestCombine(t *testing.T) {
	tests := []struct {
		name string
		n, k int
		want [][]int
	}{
		{"basic case", 4, 2, [][]int{{1, 2}, {1, 3}, {1, 4}, {2, 3}, {2, 4}, {3, 4}}},
		{"single elements", 3, 1, [][]int{{1}, {2}, {3}}},
		{"full combination", 3, 3, [][]int{{1, 2, 3}}},
		{"empty result", 4, 0, [][]int{}},
		{"invalid input", 0, 2, [][]int{}},
		{"larger case", 5, 3, [][]int{
			{1, 2, 3}, {1, 2, 4}, {1, 2, 5}, {1, 3, 4}, {1, 3, 5},
			{1, 4, 5}, {2, 3, 4}, {2, 3, 5}, {2, 4, 5}, {3, 4, 5},
		}},
		{"k greater than n", 2, 3, [][]int{}},
		{"negative n", -1, 1, [][]int{}},
		{"negative k", 3, -1, [][]int{}},
		{"n and k are 1", 1, 1, [][]int{{1}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := combine(tt.n, tt.k)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("combine(%d, %d) = %v, want %v", tt.n, tt.k, got, tt.want)
			}
		})
	}
}

func TestCombineCount(t *testing.T) {
	got := combine(10, 4)
	if len(got) != 210 {
		t.Errorf("combine(10, 4) returned %d combinations, want 210", len(got))
	}
}

func BenchmarkCombine(b *testing.B) {
	cases := []struct {
		name string
		n, k int
	}{
		{"n4_k2", 4, 2},
		{"n10_k5", 10, 5},
		{"n20_k10", 20, 10},
	}

	for _, bc := range cases {
		b.Run(bc.name, func(b *testing.B) {
			for b.Loop() {
				combine(bc.n, bc.k)
			}
		})
	}
}
