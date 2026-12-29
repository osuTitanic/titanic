# Batcher

This module provides a general purpose async batch writer, mainly for database operations.

## Why use it?

Under high concurrency (e.g. hundreds or thousands of online bancho clients), issuing a simple `INSERT` for every chat message, dm, or login makes postgres cry and shit its pants a little.

Combining writes into multi-row `INSERT` batches reduces transaction commits & WAL flushes. At the same time, request handlers can continue work even faster because they're not waiting for database write operations.

That said, you should not use this if you require a database-generated ID or constraint check before responding to a client. There's also the possibility that items may be lost of the process crashes with a SIGKILL of some sort.

## Usage

Create a batcher with a batch write function, and a single write function. In case something goes wrong with one item of the batch, it will fallback to single writes. Proceed to `Push` items from request handlers & `Close()` during shutdown.

```go
messages := batcher.New(
	app.Messages.CreateMany, app.Messages.Create,
	batcher.Options[*schemas.Message]{
		Name:          "messages",
		MaxBatch:      100,
		FlushInterval: 250 * time.Millisecond,
		BufferSize:    4096,
	},
)
defer messages.Close() // <- will write remaining items on shutdown

// Inside a request handler
messages.Push(&schemas.Message{
	SenderId: senderId,
	Target:   target,
	Message:  content,
})
```
