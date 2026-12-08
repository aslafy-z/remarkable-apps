package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// These tests run the real backend binary in the situations where it could
// stop: AppLoad crashes xochitl when a backend exits, so the process must
// still be alive several seconds later.

func buildBackend(t *testing.T) (bin, dir string) {
	t.Helper()
	if testing.Short() {
		t.Skip("builds and runs the binary for several seconds")
	}
	dir = t.TempDir()
	bin = filepath.Join(dir, "entry")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Fatalf("build: %v", err)
	}
	return bin, dir
}

// startBackend starts the binary with the socket path as AppLoad does and
// returns a channel that receives its exit status.
func startBackend(t *testing.T, bin, dir, sock string) <-chan error {
	t.Helper()
	cmd := exec.Command(bin, sock)
	cmd.Env = append(os.Environ(), survivalEnv(dir)...)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-exited
	})
	return exited
}

func expectAlive(t *testing.T, exited <-chan error, d time.Duration) {
	t.Helper()
	select {
	case err := <-exited:
		t.Fatalf("the backend exited: %v", err)
	case <-time.After(d):
	}
}

// listenSeqpacket plays AppLoad's socket: it accepts one connection and
// closes it at once. The returned channel closes after the accept.
func listenSeqpacket(t *testing.T, sock string) <-chan struct{} {
	t.Helper()
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Close(fd) })
	if err := syscall.Bind(fd, &syscall.SockaddrUnix{Name: sock}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Listen(fd, 1); err != nil {
		t.Fatal(err)
	}
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		if nfd, _, err := syscall.Accept(fd); err == nil {
			syscall.Close(nfd)
		}
	}()
	return accepted
}

func TestBinarySurvivesClosedSocket(t *testing.T) {
	bin, dir := buildBackend(t)
	sock := filepath.Join(dir, "app.sock")
	accepted := listenSeqpacket(t, sock)
	exited := startBackend(t, bin, dir, sock)
	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("the backend never connected")
	}
	expectAlive(t, exited, 5*time.Second)
}

func TestBinarySurvivesMissingSocket(t *testing.T) {
	bin, dir := buildBackend(t)
	exited := startBackend(t, bin, dir, filepath.Join(dir, "missing.sock"))
	// dial retries for 5 s before it gives up.
	expectAlive(t, exited, 8*time.Second)
}

func survivalEnv(dir string) []string {
	return []string{"HOME=" + dir, "STREAMLINE_RM_HOME=" + dir, "STREAMLINE_RM_PORT=18977", "STREAMLINE_RM_CACHE=" + filepath.Join(dir, "cache")}
}

func TestBinarySurvivesTakenPort(t *testing.T) {
	bin, dir := buildBackend(t)
	ln, err := net.Listen("tcp", ":18977")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	sock := filepath.Join(dir, "app.sock")
	listenSeqpacket(t, sock)
	exited := startBackend(t, bin, dir, sock)
	expectAlive(t, exited, 5*time.Second)
}
