package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

// Default streaming cadences; overridable per Server for tests.
const (
	defaultJobStreamInterval = 750 * time.Millisecond
	defaultConsoleInterval   = 2 * time.Second
	defaultStreamMaxDuration = 30 * time.Minute
)

func setSSEHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
}

func writeSSEEvent(w io.Writer, event string, payload any) {
	data, _ := json.Marshal(payload)
	_, _ = io.WriteString(w, "event: "+event+"\ndata: "+string(data)+"\n\n")
}

func jobTerminal(status domain.JobStatus) bool {
	return status == domain.JobSucceeded || status == domain.JobFailed || status == domain.JobCanceled
}

// streamJobLogs emits job log lines over SSE as they are appended, then a
// terminal "done" event. It polls fetch every interval and stops when the job
// reaches a terminal state, the context is canceled, or maxDuration elapses.
func streamJobLogs(ctx context.Context, w io.Writer, flush func(), fetch func() (domain.Job, error), interval, maxDuration time.Duration) {
	sent := 0
	timeout := time.NewTimer(maxDuration)
	defer timeout.Stop()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if job, err := fetch(); err == nil {
			for sent < len(job.Logs) {
				writeSSEEvent(w, "line", job.Logs[sent])
				sent++
			}
			if flush != nil {
				flush()
			}
			if jobTerminal(job.Status) {
				writeSSEEvent(w, "done", map[string]string{"status": string(job.Status)})
				if flush != nil {
					flush()
				}
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-timeout.C:
			return
		case <-ticker.C:
		}
	}
}

// newConsoleLines returns the lines in cur that are not already present at the
// tail of prev, accounting for a scrolling fixed-height capture buffer. It
// finds the largest overlap between the end of prev and the start of cur and
// returns only the trailing lines that are genuinely new.
func newConsoleLines(prev, cur []string) []string {
	maxOverlap := len(cur)
	if len(prev) < maxOverlap {
		maxOverlap = len(prev)
	}
	for overlap := maxOverlap; overlap > 0; overlap-- {
		if equalLines(cur[:overlap], prev[len(prev)-overlap:]) {
			return cur[overlap:]
		}
	}
	return cur
}

func equalLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func splitConsoleLines(text string) []string {
	trimmed := strings.TrimRight(text, "\n")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}
