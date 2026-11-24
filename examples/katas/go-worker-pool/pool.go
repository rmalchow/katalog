// Package workerpool is the starter code of the "Worker pool with channels" kata.
package workerpool

import "context"

type Job struct {
	ID    int
	Input string
}

type Result struct {
	JobID  int
	Output string
}

// Run processes jobs with exactly workers goroutines and returns one result per job,
// at the job's index. It stops early when ctx is cancelled or process fails.
func Run(ctx context.Context, workers int, jobs []Job,
	process func(context.Context, Job) (Result, error)) ([]Result, error) {
	panic("TODO: implement Run")
}
