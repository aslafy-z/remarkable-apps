package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// buildBackend compiles the real binary once per test.
func buildBackend(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "entry")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

// stillRunningAfter starts the backend on socketPath and reports whether it
// is alive after d.
func stillRunningAfter(t *testing.T, bin, socketPath string, d time.Duration) bool {
	t.Helper()
	cmd := exec.Command(bin, socketPath)
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir())
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() {
		cmd.Wait()
		close(exited)
	}()
	defer func() {
		cmd.Process.Kill()
		<-exited
	}()
	select {
	case <-exited:
		return false
	case <-time.After(d):
		return true
	}
}

func TestBackendStaysWithoutASocket(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the real binary")
	}
	bin := buildBackend(t)
	if !stillRunningAfter(t, bin, filepath.Join(t.TempDir(), "missing.sock"), 7*time.Second) {
		t.Error("the backend exited when the socket was missing")
	}
}

func TestBackendStaysAfterAppLoadClosesTheSocket(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the real binary")
	}
	bin := buildBackend(t)
	path := filepath.Join(t.TempDir(), "kube.sock")
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if err := syscall.Bind(fd, &syscall.SockaddrUnix{Name: path}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Listen(fd, 1); err != nil {
		t.Fatal(err)
	}
	// Plays AppLoad: accepts the backend, then closes the connection.
	go func() {
		if client, _, err := syscall.Accept(fd); err == nil {
			sendLikeAppLoad(t, client, msgTerminate, "close")
			syscall.Close(client)
		}
	}()
	if !stillRunningAfter(t, bin, path, 5*time.Second) {
		t.Error("the backend exited after AppLoad closed the socket")
	}
}
