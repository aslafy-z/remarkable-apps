package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// The real binary, started like AppLoad starts it, stays alive when the
// AppLoad socket closes at once and its HTTP port is already taken: a
// companion that exits while xochitl runs can crash it.
func TestBinaryStaysAliveAfterSocketCloses(t *testing.T) {
	aliveCase(t, true)
}

// Same with no socket at all at the given path.
func TestBinaryStaysAliveWithoutSocket(t *testing.T) {
	aliveCase(t, false)
}

func aliveCase(t *testing.T, withSocket bool) {
	if testing.Short() {
		t.Skip("builds and runs the binary for 5 s")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "entry")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	sock := filepath.Join(dir, "lab.sock")
	accepted := make(chan struct{})
	if !withSocket {
		close(accepted)
	} else {
		playAppLoad(t, sock, accepted)
	}
	runAndWatch(t, bin, dir, sock, accepted)
}

// playAppLoad listens on a SEQPACKET socket, accepts once and closes at once.
func playAppLoad(t *testing.T, sock string, accepted chan struct{}) {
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
	go func() {
		if nfd, _, err := syscall.Accept(fd); err == nil {
			syscall.Close(nfd)
		}
		close(accepted)
	}()
}

func runAndWatch(t *testing.T, bin, dir, sock string, accepted chan struct{}) {

	// Hold the HTTP port so that the companion cannot listen.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	cmd := exec.Command(bin, sock)
	cmd.Env = append(os.Environ(), "LAB_RM_HOME="+filepath.Join(dir, "home"), "LAB_RM_PORT="+strconv.Itoa(port))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	defer cmd.Process.Kill()

	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("the companion never connected to the socket")
	}
	select {
	case err := <-exited:
		t.Fatalf("the companion exited: %v", err)
	case <-time.After(5 * time.Second):
	}
}
