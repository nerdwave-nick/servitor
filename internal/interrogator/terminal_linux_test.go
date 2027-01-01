package interrogator

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The trials of the true terminal awaken this binary again as the servitor
// upon a pseudo-terminal of its own.
const asServitor = "SERVITOR_TRIAL_INTERROGATOR"

func TestMain(m *testing.M) {
	switch os.Getenv(asServitor) {
	case "":
		os.Exit(m.Run())
	case "raw": // as an editor holds its terminal while it awakens the servitor
		tty, _ := os.OpenFile("/dev/tty", os.O_RDWR, 0)
		modes, _ := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS)
		modes.Lflag &^= unix.ICANON
		_ = unix.IoctlSetTermios(int(tty.Fd()), unix.TCSETS, modes)
	case "behind": // once more, in a group of its own behind the scenes
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), asServitor+"=ask")
		cmd.Stdout = os.Stdout
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		_ = cmd.Run()
		os.Exit(0)
	}
	w := Machine()
	w.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	consented, err := w.Interrogator("auto", "the rite")(context.Background(), questions)
	fmt.Printf("consented=%v err=%v\n", consented, err)
	os.Exit(0)
}

// trial runs the servitor upon a pseudo-terminal, with early typed before it
// asks and answer once it has asked.
func trial(t *testing.T, role, early, answer string) string {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	defer master.Close()
	n, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Skip(err)
	}
	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Skip(err)
	}
	servant, err := os.OpenFile("/dev/pts/"+strconv.Itoa(n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip(err)
	}
	_, _ = io.WriteString(master, early)
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), asServitor+"="+role)
	cmd.Stdin = servant
	var out strings.Builder
	cmd.Stdout = &out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	servant.Close()
	shown := make(chan struct{})
	go func() {
		var seen strings.Builder
		buf := make([]byte, 4096)
		told := false
		for {
			n, err := master.Read(buf)
			seen.Write(buf[:n])
			if !told && strings.Contains(seen.String(), "[y/N]") {
				told = true
				close(shown)
			}
			if err != nil {
				return
			}
		}
	}()
	if answer != "" {
		select {
		case <-shown:
			_, _ = io.WriteString(master, answer)
		case <-time.After(10 * time.Second):
			t.Fatal("nothing was asked")
		}
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the servitor waits still")
	}
	return strings.TrimSpace(out.String())
}

func TestTheTrueTerminal(t *testing.T) {
	if got := trial(t, "ask", "", "y\n"); got != "consented=true err=<nil>" {
		t.Errorf("y: %s", got)
	}
	// What was typed before the question never answers it.
	if got := trial(t, "ask", "y\n", "n\n"); got != "consented=false err=<nil>" {
		t.Errorf("typed early: %s", got)
	}
	// Held without lines, enter would never end an answer.
	if got := trial(t, "raw", "", ""); !strings.Contains(got, "no terminal attends the invocation, and logis is nowhere") {
		t.Errorf("raw: %s", got)
	}
	// Behind the scenes, reading the terminal would halt the servitor.
	if got := trial(t, "behind", "", ""); !strings.Contains(got, "no terminal attends the invocation, and logis is nowhere") {
		t.Errorf("behind the scenes: %s", got)
	}
}
