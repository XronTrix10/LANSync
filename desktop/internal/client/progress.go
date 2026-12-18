package client

import (
	"fmt"
	"io"
	"time"

	"lansync/internal/models"
)

// ProgressTracker wraps an io.Reader to track transfer speed and emit progress events.
type ProgressTracker struct {
	io.Reader
	id          string
	filename    string
	total       int64
	transferred int64
	lastEmit    time.Time
	lastBytes   int64
	onEvent     func(name string, data ...interface{})
}

func NewProgressTracker(onEvent func(name string, data ...interface{}), reader io.Reader, filename string, total int64, prefix string) *ProgressTracker {
	return &ProgressTracker{
		Reader:   reader,
		id:       fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano()),
		filename: filename,
		total:    total,
		lastEmit: time.Now(),
		onEvent:  onEvent,
	}
}

func (pt *ProgressTracker) Read(p []byte) (int, error) {
	n, err := pt.Reader.Read(p)
	if n > 0 {
		pt.transferred += int64(n)
		now := time.Now()
		elapsed := now.Sub(pt.lastEmit).Seconds()

		// Throttle UI updates to ~4 times a second
		if elapsed >= 0.25 || pt.transferred == pt.total {
			speedBps := 0.0
			if elapsed > 0 {
				speedBps = float64(pt.transferred-pt.lastBytes) / elapsed
			}

			eta := 0
			if speedBps > 0 {
				eta = int(float64(pt.total-pt.transferred) / speedBps)
			}

			percent := 0
			if pt.total > 0 {
				percent = int((float64(pt.transferred) / float64(pt.total)) * 100)
			}

			direction := "download"
			if len(pt.id) >= 2 && pt.id[:2] == "ul" {
				direction = "upload"
			}

			if pt.onEvent != nil {
				pt.onEvent("transfer_progress", models.TransferProgress{
					ID:          pt.id,
					Filename:    pt.filename,
					Total:       pt.total,
					Transferred: pt.transferred,
					Percent:     percent,
					SpeedMBps:   speedBps / 1024 / 1024,
					ETASeconds:  eta,
					Direction:   direction,
				})
			}
			pt.lastEmit = now
			pt.lastBytes = pt.transferred
		}
	}
	return n, err
}

func (pt *ProgressTracker) GetID() string {
	return pt.id
}
