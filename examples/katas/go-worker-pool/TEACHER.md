# Teacher notes: worker pool with channels

For the teaching AI or a mentor. Do not hand over code; guide the learner to the answer.

## Usual mistakes

- Closing the jobs channel from a worker. Only the sender may close a channel; closing it from a
  receiver can panic another sender.
- Starting one goroutine per job and limiting it afterwards (or not at all).
- Not draining or not stopping on cancellation: workers block forever on a send or a receive, so
  goroutines leak after `Run` returns.
- Writing results with `append` from several goroutines. That is a data race and also loses the
  index order.
- Ignoring `ctx` in the producer loop, so jobs keep being queued after cancellation.
- Returning before the workers have exited (missing `sync.WaitGroup`).

## Questions to ask instead of answering

- "How many goroutines exist while `Run` is working on 10,000 jobs? How many should?"
- "Who closes the jobs channel, and why that one?"
- "What does a worker do when `ctx` is cancelled while it waits for a job?"
- "Two workers finish at the same moment: what do they write to, and is that safe?"
- "When `Run` returns, how do you know every goroutine you started is gone?"
- "Which tool would tell you about a data race?" (hint at `go test -race`)

## Outline of a good solution

- Create the results slice with `len(jobs)` up front; each worker writes only to the index of its job,
  so no lock is needed.
- A producer feeds job indices into a channel and stops on `ctx.Done()`, then closes the channel.
- `workers` goroutines range over the channel, call `process`, store the result, and record the first
  error once (for example with `sync.Once` or `errgroup`-like logic) while cancelling a derived context.
- A `sync.WaitGroup` makes `Run` wait for all workers before it returns the results or the first error.
- Check `workers < 1` and decide what to do; accept either an error or a default, but make it explicit.
