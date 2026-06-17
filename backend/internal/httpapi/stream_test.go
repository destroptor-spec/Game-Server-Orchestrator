package httpapi

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

func TestNewConsoleLines(t *testing.T) {
	cases := []struct {
		name string
		prev []string
		cur  []string
		want []string
	}{
		{"empty prev", nil, []string{"a", "b"}, []string{"a", "b"}},
		{"append", []string{"a", "b", "c"}, []string{"a", "b", "c", "d", "e"}, []string{"d", "e"}},
		{"scroll", []string{"a", "b", "c"}, []string{"b", "c", "d"}, []string{"d"}},
		{"no change", []string{"a", "b"}, []string{"a", "b"}, []string{}},
		{"total change", []string{"a", "b"}, []string{"x", "y"}, []string{"x", "y"}},
	}
	for _, tc := range cases {
		got := newConsoleLines(tc.prev, tc.cur)
		if len(got) != len(tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
				break
			}
		}
	}
}

func TestSplitConsoleLines(t *testing.T) {
	if got := splitConsoleLines(""); got != nil {
		t.Errorf("empty should yield nil, got %v", got)
	}
	if got := splitConsoleLines("one\ntwo\n"); len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Errorf("unexpected split: %v", got)
	}
}

func TestStreamJobLogsEmitsAndCompletes(t *testing.T) {
	calls := 0
	fetch := func() (domain.Job, error) {
		calls++
		if calls >= 3 {
			return domain.Job{Status: domain.JobSucceeded, Logs: []domain.JobLog{{Line: "a"}, {Line: "b"}, {Line: "c"}}}, nil
		}
		return domain.Job{Status: domain.JobRunning, Logs: []domain.JobLog{{Line: "a"}, {Line: "b"}}}, nil
	}
	var buf bytes.Buffer
	streamJobLogs(context.Background(), &buf, nil, fetch, time.Millisecond, 2*time.Second)

	out := buf.String()
	for _, want := range []string{`"line":"a"`, `"line":"b"`, `"line":"c"`, "event: done", `"status":"succeeded"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n%s", want, out)
		}
	}
	if n := strings.Count(out, `"line":"a"`); n != 1 {
		t.Errorf("line a emitted %d times, want 1", n)
	}
}

func TestStreamJobLogsStopsOnContextCancel(t *testing.T) {
	fetch := func() (domain.Job, error) {
		return domain.Job{Status: domain.JobRunning, Logs: []domain.JobLog{{Line: "x"}}}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	var buf bytes.Buffer
	go func() {
		streamJobLogs(ctx, &buf, nil, fetch, time.Millisecond, time.Minute)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("streamJobLogs did not stop on context cancel")
	}
}
