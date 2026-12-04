package services

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
)

// DefaultFile is the CSV read when no path is given on the command line.
const DefaultFile = "/Users/halvion/Downloads/1brc/weather_stations.csv"

// chunkSize is how many lines are grouped together before being handed to a worker.
const chunkSize = 10_000

// Stats holds the running aggregate for a group of readings.
type Stats struct {
	Sum   float64
	Min   float64
	Max   float64
	Count int64
}

func newStats() *Stats {
	return &Stats{Min: math.Inf(1), Max: math.Inf(-1)}
}

func (s *Stats) Add(v float64) {
	s.Sum += v
	s.Count++
	if v < s.Min {
		s.Min = v
	}
	if v > s.Max {
		s.Max = v
	}
}

func (s *Stats) Merge(o *Stats) {
	s.Sum += o.Sum
	s.Count += o.Count
	if o.Min < s.Min {
		s.Min = o.Min
	}
	if o.Max > s.Max {
		s.Max = o.Max
	}
}

func (s *Stats) Mean() float64 {
	if s.Count == 0 {
		return 0
	}
	return s.Sum / float64(s.Count)
}

// Result is the merged output: overall stats plus how many lines were skipped.
type Result struct {
	Global  *Stats
	Skipped int64 // malformed lines
}

func newResult() Result {
	return Result{Global: newStats()}
}

func (r *Result) merge(o Result) {
	r.Global.Merge(o.Global)
	r.Skipped += o.Skipped
}

// Process reads the file line by line, groups lines into chunks, and has
// `workers` goroutines aggregate the chunks in parallel. Each worker keeps
// its own local Result (no locking needed); they are merged at the end.
func Process(path string, workers int) (Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return Result{}, err
	}
	defer f.Close()

	chunks := make(chan []string, workers*2)
	results := make(chan Result, workers)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := newResult()
			for chunk := range chunks {
				processChunk(chunk, &local)
			}
			results <- local
		}()
	}

	// Producer: read line by line and send chunks to the workers.
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	chunk := make([]string, 0, chunkSize)
	for scanner.Scan() {
		chunk = append(chunk, scanner.Text())
		if len(chunk) == chunkSize {
			chunks <- chunk
			chunk = make([]string, 0, chunkSize)
		}
	}
	if len(chunk) > 0 {
		chunks <- chunk
	}
	close(chunks)
	scanErr := scanner.Err()

	// Wait for workers, then close results so the merge loop ends.
	go func() {
		wg.Wait()
		close(results)
	}()

	final := newResult()
	for r := range results {
		final.merge(r)
	}

	if scanErr != nil {
		return final, scanErr
	}
	return final, nil
}

func processChunk(lines []string, r *Result) {
	for _, line := range lines {
		_, value, ok := strings.Cut(line, ";")
		if !ok {
			r.Skipped++
			continue
		}
		temp, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			r.Skipped++
			continue
		}
		r.Global.Add(temp)
	}
}

func PrintResult(r Result) {
	if r.Global.Count == 0 {
		fmt.Println("No valid readings found.")
		return
	}

	g := r.Global
	fmt.Printf("Count:   %d\n", g.Count)
	fmt.Printf("Sum:     %.4f\n", g.Sum)
	fmt.Printf("Average: %.4f\n", g.Mean())
	fmt.Printf("Min:     %.4f\n", g.Min)
	fmt.Printf("Max:     %.4f\n", g.Max)
	if r.Skipped > 0 {
		fmt.Printf("Skipped %d malformed lines\n", r.Skipped)
	}
}
