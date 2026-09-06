package gzipclient

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime/trace"
	"strings"
	"testing"
	"time"
)

type closeObservation struct {
	transition  string
	mutexCaller string
}

// observeClose subscribes to the runtime's actual blocking transition, not a
// flag sampled after Close returns. synctest.Wait cannot observe this boundary:
// sync.Mutex waits are not durably blocked in a synctest bubble.
func observeClose(t *testing.T) <-chan closeObservation {
	t.Helper()
	input, output, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { input.Close(); output.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	// The test-owned decoder reads a portable inherited stdin pipe. It exits on
	// EOF even if this ownership child is terminated; no go-tool wrapper survives.
	cmd := exec.CommandContext(ctx, *closeDecoder)
	cmd.Stdin = input
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	input.Close() // Only the decoder keeps the pipe's read end alive.
	observed := make(chan closeObservation, 1)
	parsed := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		var goID, lastFunction string
		var pending closeObservation
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "M=") && pending.transition != "" {
				observed <- pending
				pending = closeObservation{}
				goID = ""
			}
			if pending.transition != "" {
				if function, _, ok := strings.Cut(strings.TrimSpace(line), " @ "); ok {
					if lastFunction == "sync.(*Mutex).Lock" {
						pending.mutexCaller = function
					}
					lastFunction = function
				}
				continue
			}
			if strings.Contains(line, `Category="gzip-close" Message="start"`) {
				for _, field := range strings.Fields(line) {
					if strings.HasPrefix(field, "G=") {
						goID = strings.TrimPrefix(field, "G=")
					}
				}
			}
			if goID == "" {
				continue
			}
			returned := strings.Contains(line, `Category="gzip-close" Message="returned"`)
			blocked := strings.Contains(line, " GoID="+goID+" Running->Waiting ")
			if returned || blocked {
				pending.transition = line
				lastFunction = ""
			}
		}
		if pending.transition != "" {
			observed <- pending
		}
		parsed <- scanner.Err()
	}()
	if err := trace.Start(output); err != nil {
		output.Close()
		if parseErr := <-parsed; parseErr != nil {
			t.Errorf("trace decoder output: %v", parseErr)
		}
		if waitErr := cmd.Wait(); waitErr != nil {
			t.Errorf("trace decoder: %v: %s", waitErr, stderr.String())
		}
		t.Fatal(err)
	}
	t.Cleanup(func() {
		trace.Stop()
		output.Close()
		if err := <-parsed; err != nil {
			t.Errorf("trace decoder output: %v", err)
		}
		if err := cmd.Wait(); err != nil {
			t.Errorf("trace decoder: %v: %s", err, stderr.String())
		}
	})
	return observed
}
