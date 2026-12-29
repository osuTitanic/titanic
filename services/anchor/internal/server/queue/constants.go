package queue

import "time"

const (
	// Starting size of the queue, and the smallest size it will shrink back to
	queueCapacity = 16

	// Max bytes allowed in the queue before disconnecting a slow client
	maxQueueSize = 2 * 1024 * 1024 // ~2 MB

	// Max number of packets sent to the socket at once
	writeBatchSize = 64

	// How long a write can take before disconnecting a stuck client
	writeTimeout = 15 * time.Second

	// How long we wait to send leftover packets after `Close` is called
	closeFlushTimeout = 2 * time.Second

	// How long to wait before shrinking an idle queue's buffer back down
	queueShrinkDelay = 30 * time.Second
)
