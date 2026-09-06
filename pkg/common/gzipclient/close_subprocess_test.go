package gzipclient

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"
)

var closeDecoder = flag.String("gzip-close-decoder", "", "private ownership-test trace decoder")

// Build only this stdin adapter, using the producer's own trace reader and
// Event.String format (the same loop as go tool trace -d=parsed). A build overlay
// places it under GOROOT for internal-import visibility without modifying the
// toolchain. Unlike /dev/stdin or inherited descriptor paths, os.Stdin works on
// every platform on which these subprocess tests can run.
func buildCloseDecoder(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// Trimpath can remove runtime.GOROOT. Let Go locate the producer's
	// toolchain before isolating the decoder build from the module cache.
	query := exec.CommandContext(ctx, "go", "env", "-json", "GOROOT", "GOVERSION")
	query.Env = append(os.Environ(), "GO111MODULE=on", "GOTOOLCHAIN="+runtime.Version())
	var stderr bytes.Buffer
	query.Stderr = &stderr
	output, err := query.Output()
	if err != nil {
		t.Fatalf("locate trace decoder toolchain: %v\n%s", err, stderr.String())
	}
	var toolchain struct{ GOROOT, GOVERSION string }
	if err := json.Unmarshal(output, &toolchain); err != nil {
		t.Fatalf("decode Go environment: %v\n%s", err, output)
	}
	if toolchain.GOROOT == "" || toolchain.GOVERSION != runtime.Version() {
		t.Fatalf("trace decoder toolchain: got %+v, want producer %s with a source root", toolchain, runtime.Version())
	}
	t.Logf("trace decoder toolchain: producer=%s selected=%s root=%s", runtime.Version(), toolchain.GOVERSION, toolchain.GOROOT)
	dir := t.TempDir()
	source := filepath.Join(dir, "main.go")
	const adapter = `package main
import (
	"fmt"
	"internal/trace"
	"io"
	"os"
)
func main() {
	if err := decode(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func decode() error {
	r, err := trace.NewReader(os.Stdin)
	if err != nil { return err }
	for {
		e, err := r.ReadEvent()
		if err == io.EOF { return nil }
		if err != nil { return err }
		if _, err := fmt.Fprintln(os.Stdout, e.String()); err != nil { return err }
	}
}
`
	if err := os.WriteFile(source, []byte(adapter), 0600); err != nil {
		t.Fatal(err)
	}
	virtual := filepath.Join(toolchain.GOROOT, "src", "cmd", "gzip-close-decoder", "main.go")
	overlay, err := json.Marshal(struct{ Replace map[string]string }{map[string]string{virtual: source}})
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(config, overlay, 0600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "decoder.exe")
	cmd := exec.CommandContext(ctx, filepath.Join(toolchain.GOROOT, "bin", "go"), "build", "-overlay="+config, "-o", binary, virtual)
	// Downloaded toolchains live in the usual module cache, where overlays are
	// forbidden. This stdlib-only build needs no modules or toolchain selection.
	cmd.Env = append(os.Environ(), "GOROOT="+toolchain.GOROOT, "GO111MODULE=off", "GOTOOLCHAIN=local", "GOMODCACHE="+filepath.Join(dir, "modcache"))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build trace decoder: %v\n%s", err, output)
	}
	return binary
}

func runCloseChild(t *testing.T, decoder string) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	// Deliberately construct the argument list: never inherit -test.trace or
	// another parent profiling flag. The child is the same (also race-enabled)
	// test binary; its assertions and decoder failures must fail this parent.
	cmd := exec.CommandContext(ctx, binary, "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.v", "-test.timeout=30s", "-gzip-close-decoder="+decoder)
	output, err := cmd.CombinedOutput()
	t.Logf("ownership child:\n%s", output)
	if err != nil {
		t.Fatalf("ownership child: %v", err)
	}
}
