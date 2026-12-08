package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startBinary builds the backend and starts it like AppLoad does.
func startBinary(t *testing.T, sock string, env ...string) (*exec.Cmd, chan error) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "entry")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, sock)
	cmd.Env = append(append(os.Environ(), "SPOTIFY_HOME="+filepath.Join(dir, "home")), env...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill() })
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	return cmd, exited
}

func listenSeqpacket(t *testing.T, sock string) int {
	t.Helper()
	lfd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Close(lfd) })
	if err := syscall.Bind(lfd, &syscall.SockaddrUnix{Name: sock}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Listen(lfd, 1); err != nil {
		t.Fatal(err)
	}
	return lfd
}

func stillAlive(t *testing.T, exited chan error, d time.Duration) {
	t.Helper()
	select {
	case err := <-exited:
		t.Fatalf("backend exited: %v", err)
	case <-time.After(d):
	}
}

// The real binary must never exit in AppLoad mode: a backend that ends
// crashed the tablet UI.
func TestBinaryNeverExits(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary and waits")
	}
	t.Run("socket closed", func(t *testing.T) {
		sock := filepath.Join(t.TempDir(), "spotify.sock")
		lfd := listenSeqpacket(t, sock)
		_, exited := startBinary(t, sock)
		cfd, _, err := syscall.Accept(lfd)
		if err != nil {
			t.Fatal(err)
		}
		syscall.Close(cfd)
		stillAlive(t, exited, 5*time.Second)
	})
	t.Run("socket missing", func(t *testing.T) {
		// dial retries for 5 s, then gives up.
		_, exited := startBinary(t, filepath.Join(t.TempDir(), "none.sock"))
		stillAlive(t, exited, 7*time.Second)
	})
	t.Run("not paired", func(t *testing.T) {
		sock := filepath.Join(t.TempDir(), "spotify.sock")
		lfd := listenSeqpacket(t, sock)
		_, exited := startBinary(t, sock)
		cfd, _, err := syscall.Accept(lfd)
		if err != nil {
			t.Fatal(err)
		}
		defer syscall.Close(cfd)
		sendLikeAppLoad(t, cfd, msgNewCoordinator, "1")
		sendLikeAppLoad(t, cfd, msgApp, `{"op":"hello","req":1}`)
		sendLikeAppLoad(t, cfd, msgTerminate, "")
		buf := make([]byte, 64<<10)
		got := ""
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) && !strings.Contains(got, `"ev":"hello"`) {
			n, err := syscall.Read(cfd, buf)
			if err != nil {
				t.Fatal(err)
			}
			got += string(buf[:n])
		}
		if !strings.Contains(got, `"ev":"ready"`) || !strings.Contains(got, `"paired":false`) {
			t.Fatalf("answers: %s", got)
		}
		stillAlive(t, exited, 2*time.Second)
	})
}
