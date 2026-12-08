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

// The real binary, started as AppLoad starts it, must still run 5 s after
// AppLoad closed the socket at once, and also when its port is taken. Any
// exit of a backend under AppLoad crashes the tablet UI.
func TestBinaryStaysAlive(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	bin := filepath.Join(t.TempDir(), "entry")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	busyPort := busy.Addr().(*net.TCPAddr).Port

	cases := []struct {
		name string
		port int
		sock func(t *testing.T) string
	}{
		{"socket closed at once", freePort(t), closingSocket},
		{"no socket at all", freePort(t), func(t *testing.T) string { return filepath.Join(t.TempDir(), "none.sock") }},
		{"port taken", busyPort, closingSocket},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cmd := exec.Command(bin, c.sock(t))
			cmd.Env = append(os.Environ(), "TELLTALE_RM_HOME="+t.TempDir(), "TELLTALE_RM_PORT="+strconv.Itoa(c.port))
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			go func() { exited <- cmd.Wait() }()
			select {
			case err := <-exited:
				t.Fatalf("the backend exited: %v", err)
			case <-time.After(5 * time.Second):
			}
			_ = cmd.Process.Kill()
			<-exited
		})
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// closingSocket is an AppLoad socket that accepts the backend and closes the
// connection right away.
func closingSocket(t *testing.T) string {
	t.Helper()
	path, accepted := listenAppLoad(t)
	go func() {
		if fd, ok := <-accepted; ok {
			syscall.Close(fd)
		}
	}()
	return path
}
