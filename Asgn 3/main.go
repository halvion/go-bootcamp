package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"

	"weather/services"
)

// Usage: go run . [file] [workers]
func main() {
	path := services.DefaultFile
	if len(os.Args) >= 2 {
		path = os.Args[1]
	}

	workers := runtime.NumCPU()
	if len(os.Args) >= 3 {
		n, err := strconv.Atoi(os.Args[2])
		if err != nil || n <= 0 {
			fmt.Println("workers must be a positive integer")
			os.Exit(1)
		}
		workers = n
	}

	start := time.Now()
	result, err := services.Process(path, workers)
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}

	services.PrintResult(result)
	fmt.Printf("\nProcessed with %d workers in %s\n", workers, time.Since(start))
}
