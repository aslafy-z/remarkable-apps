package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// AppLoad crashes the UI when a backend exits, so the real binary must
// stay alive when its socket is missing or closed by the other side.
func TestBinaryNeverExits(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "entry")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	closedSock := filepath.Join(dir, "closed.sock")
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if err := syscall.Bind(fd, &syscall.SockaddrUnix{Name: closedSock}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Listen(fd, 1); err != nil {
		t.Fatal(err)
	}
	go func() {
		if nfd, _, err := syscall.Accept(fd); err == nil {
			syscall.Close(nfd)
		}
	}()

	for name, sock := range map[string]string{"missing": filepath.Join(dir, "none.sock"), "closed": closedSock} {
		cmd := exec.Command(bin, sock)
		cmd.Env = append(os.Environ(), "MONDE_DATA="+filepath.Join(dir, "data"))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			t.Errorf("%s socket: backend exited: %v", name, err)
		case <-time.After(6 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}
}
