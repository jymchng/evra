package main

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestReadPipedStdinData(t *testing.T) {
	data, waited, err := readPipedStdin(strings.NewReader("hello\nworld"), time.Second)
	if err != nil || waited || string(data) != "hello\nworld" {
		t.Fatalf("got %q waited=%v err=%v", data, waited, err)
	}
}

func TestReadPipedStdinIdlePipeGivesUp(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	start := time.Now()
	data, waited, err := readPipedStdin(r, 50*time.Millisecond)
	if err != nil || !waited || len(data) != 0 {
		t.Fatalf("got %q waited=%v err=%v", data, waited, err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("waited too long: %v", time.Since(start))
	}
}

func TestReadPipedStdinSlowWriterAfterFirstByte(t *testing.T) {
	r, w := io.Pipe()
	go func() {
		w.Write([]byte("a"))
		time.Sleep(100 * time.Millisecond)
		w.Write([]byte("b"))
		w.Close()
	}()
	data, waited, err := readPipedStdin(r, 50*time.Millisecond)
	if err != nil || waited || string(data) != "ab" {
		t.Fatalf("got %q waited=%v err=%v", data, waited, err)
	}
}
