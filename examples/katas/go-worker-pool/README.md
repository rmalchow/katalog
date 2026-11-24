# Worker pool with channels

## What is a worker pool?

A worker pool is a fixed number of goroutines that all take work from the same queue. Instead of
starting one goroutine per job, which gets expensive and uncontrolled when there are thousands of
jobs, you start N workers once and let them pick up jobs one after another.

In Go the queue is usually a channel: the producer sends jobs into it, each worker receives from it
in a loop, and closing the channel tells the workers that no more jobs will come. A pool also has to
decide what happens to the results, and what happens when the work is cancelled or fails.

## Your task

`pool.go` contains the types `Job` and `Result` and a function that currently panics:

```go
func Run(ctx context.Context, workers int, jobs []Job,
	process func(context.Context, Job) (Result, error)) ([]Result, error)
```

Implement `Run` so that it:

- starts exactly `workers` goroutines and never runs more than `workers` jobs at the same time;
- returns one result per job, at the same index as the job in `jobs`, whatever order they finish in;
- stops handing out new jobs when `ctx` is cancelled or `process` returns an error, waits for the
  jobs already running, and returns the first error;
- leaves no goroutine behind when it returns, and has no data races.

## Try it

Write your own small test or `main` in this directory (package `workerpool`, or a `main` package
that imports `example.com/workerpool`). Use a `process` function that sleeps and counts how many
calls run at once. Run it with:

```
go run .
go test -race ./...
```
