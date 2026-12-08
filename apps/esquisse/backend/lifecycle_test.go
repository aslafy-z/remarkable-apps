package main

import (
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// AppLoad crashes the tablet UI when a backend exits, so the real binary
// must stay alive whatever happens to its socket.

func buildBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "entry")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func survives(t *testing.T, cmd *exec.Cmd, d time.Duration) {
	t.Helper()
	cmd.Env = append(cmd.Environ(), "ESQUISSE_DATA_DIR="+t.TempDir(), "ESQUISSE_CONFIG_DIR="+t.TempDir())
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		t.Fatalf("backend exited: %v", err)
	case <-time.After(d):
	}
	cmd.Process.Kill()
	<-exited
}

func TestBinarySurvivesMissingSocket(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	bin := buildBinary(t)
	survives(t, exec.Command(bin, filepath.Join(t.TempDir(), "absent.sock")), 8*time.Second)
}

func TestBinarySurvivesClosedSocket(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	bin := buildBinary(t)
	path := filepath.Join(t.TempDir(), "esquisse.sock")
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if err := syscall.Bind(fd, &syscall.SockaddrUnix{Name: path}); err != nil {
		t.Fatal(err)
	}
	syscall.Listen(fd, 1)
	go func() {
		nfd, _, err := syscall.Accept(fd)
		if err == nil {
			// Terminate, then close: what AppLoad does at worst.
			syscall.Write(nfd, []byte{0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0})
			syscall.Write(nfd, nil)
			time.Sleep(100 * time.Millisecond)
			syscall.Close(nfd)
		}
	}()
	survives(t, exec.Command(bin, path), 5*time.Second)
}
