package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// The companion must never exit: when a backend goes away, AppLoad 0.4.2
// writes to its dead socket and the tablet's UI crashes. These tests run
// the real main as a child process (switch in TestMain) and check it is
// still alive five seconds later.
func TestMain(m *testing.M) {
	if os.Getenv("PHOTOS_RM_RUN_MAIN") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// startCompanion runs main with the socket path as AppLoad passes it.
func startCompanion(t *testing.T, sock string, port int) chan error {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], sock)
	cmd.Env = append(os.Environ(), "PHOTOS_RM_RUN_MAIN=1",
		"PHOTOS_RM_HOME="+filepath.Join(dir, "home"), "PHOTOS_RM_CACHE="+filepath.Join(dir, "cache"),
		fmt.Sprintf("PHOTOS_RM_PORT=%d", port))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { cmd.Process.Kill() })
	return exited
}

func aliveAfter(t *testing.T, exited chan error, d time.Duration) {
	t.Helper()
	select {
	case err := <-exited:
		t.Fatalf("companion exited: %v", err)
	case <-time.After(d):
	}
}

func serving(t *testing.T, port int) {
	t.Helper()
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
	if err != nil {
		t.Fatalf("companion alive but not serving: %v", err)
	}
	c.Close()
}

func TestCompanionOutlivesItsAppLoadSocket(t *testing.T) {
	if testing.Short() {
		t.Skip("takes five seconds")
	}
	sock := filepath.Join(t.TempDir(), "photos.sock")
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if err := syscall.Bind(fd, &syscall.SockaddrUnix{Name: sock}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Listen(fd, 1); err != nil {
		t.Fatal(err)
	}
	port := freePort(t)
	exited := startCompanion(t, sock, port)
	// Accept the companion, then close as a crashed AppLoad would.
	nfd, _, err := syscall.Accept(fd)
	if err != nil {
		t.Fatal(err)
	}
	syscall.Close(nfd)
	aliveAfter(t, exited, 5*time.Second)
	serving(t, port)
}

func TestCompanionSurvivesAMissingSocket(t *testing.T) {
	if testing.Short() {
		t.Skip("takes seven seconds")
	}
	port := freePort(t)
	// dial gives up after five seconds of ENOENT.
	exited := startCompanion(t, filepath.Join(t.TempDir(), "absent.sock"), port)
	aliveAfter(t, exited, 7*time.Second)
	serving(t, port)
}

func TestCompanionWaitsForATakenPort(t *testing.T) {
	if testing.Short() {
		t.Skip("takes five seconds")
	}
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	exited := startCompanion(t, filepath.Join(t.TempDir(), "absent.sock"), port)
	aliveAfter(t, exited, 5*time.Second)
	// It takes the port once the other holder lets it go.
	ln.Close()
	time.Sleep(3 * time.Second)
	serving(t, port)
	aliveAfter(t, exited, time.Second)
}
