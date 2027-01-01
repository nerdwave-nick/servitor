package invocation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/nerdwave-nick/servitor/internal/placeholder"
)

// Speaking a command. Each command runs in a process group of its own, its
// standard input empty and its standard output and error captured together
// (never printed: the caller decides what to show of a step's Output).
//
// When its patience runs out the whole group is slain with SIGKILL and the
// step falls. When it ends in triumph, children it sent into the background
// live on: should they still hold its output open, the servitor waits only
// linger before it stops listening, so the invocation never hangs on them.
// A child that keeps speaking into the closed output afterwards is struck
// by SIGPIPE; children meant to outlive their step should send their words
// elsewhere (e.g. `swaybg … >/dev/null 2>&1 &`).

// linger is how long the servitor keeps listening after a command ended
// while its children still hold its output open (exec.Cmd.WaitDelay).
const linger = 500 * time.Millisecond

// maxEcho is how much a command's output is kept: its last words.
const maxEcho = 64 << 10

// voice is one command made ready to be spoken.
type voice struct {
	argv     []string
	dir      string   // where it is spoken: the rite's directory
	env      []string // the whole environment it is spoken in
	patience time.Duration
}

// speak runs the command to its end and returns what it uttered.
func (v voice) speak(halt context.Context) (string, error) {
	return Utter(halt, Utterance{Argv: v.argv, Dir: v.dir, Env: v.env, Patience: v.patience})
}

// Utterance is one command as the servitor speaks it: its words, the hall
// and the whole environment it is spoken in, and its patience.
type Utterance struct {
	Argv     []string
	Dir      string
	Env      []string
	Patience time.Duration
	// Session speaks the command in a session of its own, which it leads
	// with its process group: the exalted servitor's speech, which no
	// terminal may reach.
	Session bool
	// Summoned, when set, is told the process group of the command once it
	// is awakened, so that whatever it leaves behind may be slain later.
	Summoned func(pgid int)
	// Answer, when set, hears what the command speaks on its standard output
	// alone, apart from its laments.
	Answer io.Writer
}

// DeathMark is how a command ended that ended by itself, yet not in triumph.
type DeathMark struct{ Mark int }

func (d *DeathMark) Error() string {
	return fmt.Sprintf("it ended bearing the death-mark %d, a sign that its work was not done", d.Mark)
}

// Unawakened is why a command never began: nothing it would do was done.
type Unawakened struct{ error }

func (u *Unawakened) Unwrap() error { return u.error }

// shared is an echo spoken to by more than one voice at once.
type shared struct {
	mu sync.Mutex
	echo
}

func (s *shared) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.echo.Write(p)
}

// Utter speaks u to its end, as every command of a rite is spoken, and
// returns its last words; the error is the grimdark words of how it fell,
// nil for triumph. halt slays it, as the master's halt does.
func Utter(halt context.Context, u Utterance) (string, error) {
	ctx, cancel := context.WithTimeout(halt, u.Patience)
	defer cancel()
	cmd := exec.CommandContext(ctx, u.Argv[0], u.Argv[1:]...)
	cmd.Dir, cmd.Env = u.Dir, u.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: !u.Session, Setsid: u.Session}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = linger
	var out shared
	cmd.Stdout, cmd.Stderr = &out, &out
	if u.Answer != nil {
		cmd.Stdout = io.MultiWriter(&out, u.Answer)
	}
	err := cmd.Start()
	began := err == nil
	if began {
		if u.Summoned != nil {
			u.Summoned(cmd.Process.Pid)
		}
		err = cmd.Wait()
	}
	out.mu.Lock()
	defer out.mu.Unlock()
	fell := u.judge(ctx, err)
	if fell != nil && !began {
		fell = &Unawakened{fell}
	}
	return string(out.b), fell
}

// judge speaks the grimdark words for how a command ended; nil is triumph.
func (u Utterance) judge(ctx context.Context, err error) error {
	var exit *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return errHalted
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("its patience of %v ran out, and the servitor slew it together with every process "+
			"it had summoned", u.Patience)
	case err == nil, errors.Is(err, exec.ErrWaitDelay):
		return nil
	case errors.As(err, &exit) && exit.Exited():
		return &DeathMark{exit.ExitCode()}
	case errors.As(err, &exit):
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return fmt.Errorf("it was struck down by the signal %q before it could end", ws.Signal())
		}
	}
	return fmt.Errorf("it could not be awakened: %w", lament(u.Argv[0], unwrapStart(err)))
}

// errHalted is the heresy of a step the master halted, or would have begun
// after the halt.
var errHalted = errors.New("the invocation was halted at its master's command; the servitor slew whatever the " +
	"step had summoned and began no further step")

// unwrapStart lays bare the cause of a failed start, beneath the plain
// words exec wraps it in.
func unwrapStart(err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	var ee *exec.Error
	if errors.As(err, &ee) {
		return ee.Err
	}
	return err
}

// echo keeps the last maxEcho bytes a command uttered.
type echo struct{ b []byte }

func (e *echo) Write(p []byte) (int, error) {
	e.b = append(e.b, p...)
	if over := len(e.b) - maxEcho; over > 0 {
		e.b = append(e.b[:0], e.b[over:]...)
	}
	return len(p), nil
}

// Variables of the environment every incantation and litany is spoken in.
const (
	envAspect            = "SERVITOR_ASPECT"
	envFormerAspect      = "SERVITOR_FORMER_ASPECT"
	envRite              = "SERVITOR_RITE"
	envInscriptionPrefix = "SERVITOR_INSCRIPTION_"
)

// environ is the environment of the servitor with the invocation's own
// variables set: the aspect, the former aspect, the rite and every declared
// inscription (empty when unset). Inscriptions inherited from an enclosing
// invocation are cast out, so a command sees only its own rite's. An edict
// bears no aspect: its commands see neither aspect nor former aspect, not
// even those of an enclosing invocation.
func environ(dir string, edict bool, v placeholder.Values, keys []string) []string {
	var env []string
	for _, kv := range os.Environ() {
		inherited := strings.HasPrefix(kv, envInscriptionPrefix) ||
			edict && (strings.HasPrefix(kv, envAspect+"=") || strings.HasPrefix(kv, envFormerAspect+"="))
		if !inherited {
			env = append(env, kv)
		}
	}
	env = append(env, "PWD="+dir)
	if !edict {
		env = append(env, envAspect+"="+v.Aspect, envFormerAspect+"="+v.Former)
	}
	env = append(env, envRite+"="+v.Rite)
	for _, k := range keys {
		env = append(env, placeholder.InscriptionVariable(k)+"="+v.Inscriptions[k])
	}
	return env
}
