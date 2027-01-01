// Package interrogator asks the master for the consent a lexmechanic needs
// before a deed that has a price, wherever they are: at the terminal when
// one attends the invocation, else through a window of logis. The cogitator
// asks by a dialog of its own and never calls upon this package.
//
// Every question is put at once, and one answer serves them all. Whatever is
// not a plain consent is a refusal; that nobody could be asked, or nobody
// answered, is told as an error.
package interrogator

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/nerdwave-nick/servitor/internal/invocation"
	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// Patience is how long a window of logis waits for its answer. It may have
// risen where nobody sits, and the rite is held until it is answered. At a
// terminal the master is there, and may take their time.
const Patience = 10 * time.Second

// World is where the master is sought. Machine is the machine's own; the
// trials raise worlds of their own.
type World struct {
	// Terminal opens the terminal that attends the invocation, when the
	// master can answer there.
	Terminal func() (io.ReadWriteCloser, error)
	// LookPath finds logis upon the PATH.
	LookPath func(file string) (string, error)
	Patience time.Duration // of a window of logis
}

// Machine is the world of the machine itself.
func Machine() World { return World{Terminal: terminal, LookPath: exec.LookPath, Patience: Patience} }

// errUnattended is why the terminal cannot be asked at.
var errUnattended = errors.New("no terminal attends the invocation")

// terminal opens the controlling terminal. The servitor must stand in its
// foreground: a process behind the scenes that reads it is halted instead of
// answered. What was typed before the question was seen is cast away, lest it
// consent unread.
func terminal() (io.ReadWriteCloser, error) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, errUnattended
	}
	fd := int(f.Fd())
	group, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	if err != nil || group != unix.Getpgrp() {
		_ = f.Close()
		return nil, errUnattended
	}
	// Another program holds a terminal that gives no lines, such as an editor
	// that awakened the servitor: enter would never end the answer there.
	if modes, err := unix.IoctlGetTermios(fd, unix.TCGETS); err != nil || modes.Lflag&unix.ICANON == 0 {
		_ = f.Close()
		return nil, errUnattended
	}
	_ = unix.IoctlSetInt(fd, unix.TCFLSH, unix.TCIFLUSH)
	return f, nil
}

// Interrogator asks for the consents of deed, such as `the rite "focus"`, by
// the interrogator the settings name.
func (w World) Interrogator(setting, deed string) invocation.Interrogator {
	return func(ctx context.Context, qs []invocation.Question) (bool, error) {
		switch setting {
		case librarium.InterrogatorOff:
			return false, errors.New("the settings forbid asking (\"interrogator\": \"off\")")
		case librarium.InterrogatorLogis:
			return w.logis(ctx, deed, qs)
		}
		tty, err := w.Terminal()
		switch {
		case err == nil:
			defer tty.Close()
			return ask(ctx, tty, deed, qs)
		case setting == librarium.InterrogatorTerminal:
			return false, err
		}
		consented, err := w.logis(ctx, deed, qs)
		if err != nil {
			err = fmt.Errorf("%w, and %w", errUnattended, err)
		}
		return consented, err
	}
}

// ask puts the questions upon the terminal tty, and waits for a line.
func ask(ctx context.Context, tty io.ReadWriter, deed string, qs []invocation.Question) (bool, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "⚙ %s awaits your consent:\n", capital(deed))
	for _, q := range qs {
		fmt.Fprintf(&b, "  %s  (%s)\n", q.Words, strings.Join(q.Askers, ", "))
	}
	b.WriteString("Do you consent? [y/N] ")
	if _, err := io.WriteString(tty, b.String()); err != nil {
		return false, fmt.Errorf("the terminal cannot be written: %w", err)
	}
	answer := make(chan string, 1)
	go func() {
		line, err := bufio.NewReader(tty).ReadString('\n')
		if err != nil { // the terminal is gone, or the line was never ended
			line = ""
			_, _ = io.WriteString(tty, "\n")
		}
		answer <- line
	}()
	select {
	case line := <-answer:
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
			return true, nil
		}
		return false, nil
	case <-ctx.Done():
		_, _ = io.WriteString(tty, "\n")
		return false, ctx.Err()
	}
}

// noColumn is a column no row has. logis chooses the row that matches what is
// typed best, and words meant for another window would soon match the question
// and choose its consent: matched against nothing, typing chooses no row at
// all, and only the arrows do.
const noColumn = "9"

// The rows of a window of logis. Refusal stands first and is the one chosen
// when it opens, so that a stray Return changes nothing; every row but
// consent refuses.
const (
	refusal = iota
	consent
)

// logis asks through a window of logis, which closes when its caller is
// slain.
func (w World) logis(ctx context.Context, deed string, qs []invocation.Question) (bool, error) {
	path, err := w.LookPath("logis")
	if err != nil {
		return false, errors.New("logis is nowhere to be found upon the PATH")
	}
	rows := []string{refusal: "Refuse\tnothing is changed"}
	for i, q := range qs {
		for j, line := range fold(fmt.Sprintf("%s (%s)", q.Words, strings.Join(q.Askers, ", ")), rowWidth) {
			head := ""
			if i == 0 && j == 0 {
				head = "Consent"
			}
			rows = append(rows, head+"\t"+line)
		}
	}
	bounded, cancel := context.WithTimeout(ctx, w.Patience)
	defer cancel()
	cmd := exec.CommandContext(bounded, path, "--dmenu", "--index", "--only-match", "--match-nth="+noColumn, "--lines="+strconv.Itoa(min(len(rows), 12)),
		"--width="+strconv.Itoa(rowWidth+16), "--prompt="+capital(deed)+": ", "--placeholder=do you consent?")
	cmd.Stdin = strings.NewReader(strings.Join(rows, "\n") + "\n")
	var out, lament bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &lament
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return false, ctx.Err()
	case bounded.Err() != nil:
		return false, fmt.Errorf("nobody answered the window of logis within %v", w.Patience)
	case err == nil:
		return strings.TrimSpace(out.String()) == strconv.Itoa(consent), nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return false, nil // dismissed
	}
	why := strings.TrimSpace(lament.String())
	if why == "" {
		why = err.Error()
	}
	return false, fmt.Errorf("logis could not ask: %s", why)
}

// rowWidth is how many characters of a question one row holds: logis cuts a
// row that is wider than its window, and with it perhaps what is at stake.
const rowWidth = 84

// fold breaks words into rows of at most width characters, between words; a
// single word longer than that is broken where it must be.
func fold(words string, width int) []string {
	var rows []string
	var row []rune
	for _, w := range strings.Fields(words) {
		word := []rune(w)
		if len(row) > 0 && len(row)+1+len(word) > width {
			rows, row = append(rows, string(row)), nil
		}
		if len(row) > 0 {
			row = append(row, ' ')
		}
		row = append(row, word...)
		for len(row) > width {
			rows, row = append(rows, string(row[:width])), row[width:]
		}
	}
	return append(rows, string(row))
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
