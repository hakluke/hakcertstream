package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWriteDomainsFlushesImmediately(t *testing.T) {
	var underlying bytes.Buffer
	w := bufio.NewWriterSize(&underlying, 4096)

	if err := writeDomains(w, []string{"*.example.com", "www.example.com"}); err != nil {
		t.Fatalf("writeDomains: %v", err)
	}

	got := underlying.String()
	want := "example.com\nwww.example.com\n"
	if got != want {
		t.Fatalf("flushed output = %q, want %q", got, want)
	}
}

func TestDefaultCertStreamURL(t *testing.T) {
	if defaultCertStreamURL != "wss://certstream.calidog.io" {
		t.Fatalf("default URL = %q, want wss://certstream.calidog.io", defaultCertStreamURL)
	}
}

func TestCertStreamEventStreamCustomURL(t *testing.T) {
	srv, wsURL := startCertStreamServer(t, []map[string]interface{}{
		{
			"message_type": "certificate_update",
			"data": map[string]interface{}{
				"leaf_cert": map[string]interface{}{
					"all_domains": []interface{}{"*.custom.test", "custom.test"},
				},
			},
		},
	})
	defer srv.Close()

	stream, errStream := certStreamEventStream(wsURL, true)

	select {
	case jq := <-stream:
		domains, err := jq.ArrayOfStrings("data", "leaf_cert", "all_domains")
		if err != nil {
			t.Fatalf("decode domains: %v", err)
		}
		if len(domains) != 2 || domains[0] != "*.custom.test" || domains[1] != "custom.test" {
			t.Fatalf("domains = %#v", domains)
		}
	case err := <-errStream:
		t.Fatalf("stream error: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for certstream event")
	}
}

func TestBinaryURLFlagAndFlushedOutput(t *testing.T) {
	bin := buildTestBinary(t)

	srv, wsURL := startCertStreamServer(t, []map[string]interface{}{
		{
			"message_type": "certificate_update",
			"data": map[string]interface{}{
				"leaf_cert": map[string]interface{}{
					"all_domains": []interface{}{"*.piped.test", "piped.test"},
				},
			},
		},
	})
	defer srv.Close()

	cmd := exec.Command(bin, "-url", wsURL)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	gotCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		buf := make([]byte, 256)
		var out strings.Builder
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			n, err := stdout.Read(buf)
			if n > 0 {
				out.Write(buf[:n])
				if strings.Count(out.String(), "\n") >= 2 {
					gotCh <- out.String()
					return
				}
			}
			if err != nil {
				errCh <- err
				return
			}
		}
		gotCh <- out.String()
	}()

	select {
	case err := <-errCh:
		t.Fatalf("read stdout: %v", err)
	case got := <-gotCh:
		if !strings.Contains(got, "piped.test\n") {
			t.Fatalf("stdout = %q, want flushed domains including piped.test", got)
		}
		if strings.Contains(got, "*.piped.test") {
			t.Fatalf("stdout still contains wildcard prefix: %q", got)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for flushed stdout from piped process")
	}
}

func TestBinaryHelpMentionsURLFlag(t *testing.T) {
	bin := buildTestBinary(t)
	cmd := exec.Command(bin, "-h")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if _, ok := err.(*exec.ExitError); !ok {
			t.Fatalf("run -h: %v\n%s", err, out)
		}
	}
	if !strings.Contains(string(out), "-url") {
		t.Fatalf("help output missing -url flag: %s", out)
	}
	if !strings.Contains(string(out), defaultCertStreamURL) {
		t.Fatalf("help output missing default URL: %s", out)
	}
}

func buildTestBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "hakcertstream")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = "."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func startCertStreamServer(t *testing.T, events []map[string]interface{}) (*httptest.Server, string) {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for _, event := range events {
			payload, err := json.Marshal(event)
			if err != nil {
				return
			}
			if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
		}
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	return srv, wsURL
}
