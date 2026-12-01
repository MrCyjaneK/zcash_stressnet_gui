package stack

import (
	"strings"
	"testing"
	"time"
)

func TestLastLines(t *testing.T) {
	got := lastLines("a\nb\nc\nd\n", 2)
	if got != "c\nd" {
		t.Fatalf("got %q", got)
	}
}

func TestTailWriterNotifiesWhileWriting(t *testing.T) {
	var got string
	w := &tailWriter{
		max: 1024,
		onChange: func(text string) {
			got = text
		},
	}
	if _, err := w.Write([]byte("compiling zebra\n")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "compiling zebra") {
		t.Fatalf("callback got %q", got)
	}

	// A second write inside the throttle window updates the buffer
	// without another callback. The stored text still includes it.
	if _, err := w.Write([]byte("still going\n")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "still going") {
		t.Fatal("second write should be throttled")
	}
	time.Sleep(220 * time.Millisecond)
	if _, err := w.Write([]byte("done\n")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "done") || !strings.Contains(got, "still going") {
		t.Fatalf("later callback got %q", got)
	}
}
