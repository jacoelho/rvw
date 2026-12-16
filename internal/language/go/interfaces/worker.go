package interfaces

import (
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jacoelho/rvw/internal/iface"
)

type packet struct {
	Outcome *iface.Outcome
	Package string
	Failure string
	Rows    []iface.Extracted
}

func workerName(parent int) string {
	return "rvw-go-analysis-" + strconv.Itoa(parent)
}

// RunWorker handles a private child invocation. The Go parser, type checker and apidiff
// cannot be preempted in-process. apidiff may also write diagnostics directly to stdout.
func RunWorker() (int, bool) {
	if os.Args[0] == "go" {
		return execGo()
	}
	if len(os.Args) == 1 && os.Args[0] == ownerName(os.Getppid()) {
		if err := supervise(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1, true
		}
		return 0, true
	}
	if len(os.Args) != 1 || os.Args[0] != workerName(os.Getppid()) {
		return 0, false
	}
	syscall.CloseOnExec(3)
	reply := os.NewFile(3, "analysis")
	info, err := reply.Stat()
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		return reject("reply descriptor is not a pipe")
	}
	dir, err := os.Getwd()
	if err != nil || !strings.HasPrefix(filepath.Base(dir), "rvw-interfaces-") {
		return reject("not started in an analysis directory")
	}
	dec, enc := gob.NewDecoder(os.Stdin), gob.NewEncoder(reply)
	var in input
	if err := dec.Decode(&in); err != nil {
		return reject("read request: " + err.Error())
	}
	if !in.local() {
		return reject("request names paths outside the analysis directory or exceeds the module budget")
	}
	scope, toolErr := buildScope(context.Background())
	if toolErr == nil {
		if err := installGo(dir); err != nil {
			if sendErr := enc.Encode(packet{Failure: err.Error()}); sendErr != nil {
				return reject("send failure: " + sendErr.Error())
			}
			return 0, true
		}
	}
	var pipeErr error
	out := compare(context.Background(), dir, in, scope, toolErr, func(pkg string, rows []iface.Extracted) bool {
		pipeErr = enc.Encode(packet{Package: pkg, Rows: rows})
		if pipeErr != nil {
			return false
		}
		var more bool
		pipeErr = dec.Decode(&more)
		return pipeErr == nil && more
	})
	if pipeErr == nil {
		pipeErr = enc.Encode(packet{Outcome: &out})
	}
	if pipeErr != nil {
		return reject("exchange results: " + pipeErr.Error())
	}
	return 0, true
}

func reject(reason string) (int, bool) {
	fmt.Fprintln(os.Stderr, "Go analysis worker: "+reason)
	return 1, true
}

// x/tools/internal/gocommand starts a separate process group on every invocation.
// Rejoin our group before exec so one cancellation stops type checking, go and its compilers.
func installGo(dir string) error {
	if strings.Contains(dir, ":") {
		return errors.New("temporary directory cannot be a PATH entry")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	bin := filepath.Join(dir, workerName(os.Getpid()))
	if err := os.Mkdir(bin, 0o700); err != nil { //nolint:gosec // private worker directory and a generated process name
		return err
	}
	if err := os.Symlink(self, filepath.Join(bin, "go")); err != nil {
		return err
	}
	return os.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

func execGo() (int, bool) {
	first, rest, ok := strings.Cut(os.Getenv("PATH"), ":")
	parent := os.Getppid()
	if !ok || !strings.HasPrefix(filepath.Base(filepath.Dir(first)), "rvw-interfaces-") {
		return 0, false
	}
	if len(os.Args) < 2 || filepath.Base(first) != workerName(parent) {
		return reject("go shim started outside its worker")
	}
	switch os.Args[1] {
	case "env", "version", "list":
	default:
		return reject("go " + os.Args[1] + " is not allowed during offline analysis")
	}
	if err := syscall.Setpgid(0, parent); err != nil {
		return reject("join the worker process group: " + err.Error())
	}
	if err := os.Setenv("PATH", rest); err != nil {
		return reject("restore PATH: " + err.Error())
	}
	goPath, err := exec.LookPath("go")
	if err != nil {
		return reject("find go: " + err.Error())
	}
	if err := syscall.Exec(goPath, os.Args, os.Environ()); err != nil { //nolint:gosec // go from the original PATH, with the package loader's arguments
		return reject("run go: " + err.Error())
	}
	return 0, true
}

func (in input) local() bool {
	for _, d := range in.Dirs {
		if !filepath.IsLocal(d) || d != filepath.Clean(d) {
			return false
		}
	}
	return localModules(in.Old, in.Dirs) && localModules(in.New, in.Dirs)
}

func localModules(modules []module, dirs []string) bool {
	left := maxModuleBytes
	seen := make([]bool, len(dirs))
	for _, m := range modules {
		if m.Root != "" && (!filepath.IsLocal(m.Root) || m.Root != filepath.Clean(m.Root)) {
			return false
		}
		if len(m.Dirs) == 0 || m.OverBudget != (m.Path == "" && m.Failure == "") {
			return false
		}
		for _, i := range m.Dirs {
			if i < 0 || i >= len(dirs) || seen[i] || !within(dirs[i], m.Root) {
				return false
			}
			seen[i] = true
		}
		left -= m.expandedBytes(dirs)
		if left < 0 {
			return false
		}
	}
	return true
}

func ownerName(parent int) string {
	return "rvw-go-snapshot-" + strconv.Itoa(parent)
}

// A forced CLI exit closes the control pipe even if no Go defer runs. The owner
// outlives that exit just long enough to stop the process group and remove its trees.
func supervise() (err error) {
	// The review can exit before reading the directory name. Handle EPIPE
	// through the normal error path so the snapshot is still removed.
	signal.Ignore(syscall.SIGPIPE)
	control := os.NewFile(3, "review lifetime")
	if control == nil {
		return errors.New("missing review lifetime pipe")
	}
	syscall.CloseOnExec(3)
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(root, "rvw-interfaces-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	if err = gob.NewEncoder(os.Stdout).Encode(dir); err != nil {
		return err
	}
	// Do not race a writer still materialising the trees. The request starts
	// after both writes, or EOF means the review has already given up.
	var ready [1]byte
	if _, err = io.ReadFull(os.Stdin, ready[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	go func() {
		var stop [1]byte
		_, readErr := control.Read(stop[:])
		cancel(readErr)
	}()
	return analyse(ctx, dir)
}

func analyse(ctx context.Context, dir string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, self) //nolint:gosec // re-executes this absolute executable only
	cmd.Args = []string{workerName(os.Getpid())}
	cmd.Dir = dir
	cmd.Stdin = os.Stdin
	cmd.ExtraFiles = []*os.File{os.Stdout}
	crash := &prefix{max: 4 << 10}
	cmd.Stderr = crash
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if err = os.WriteFile(filepath.Join(dir, "mode"), []byte("off\n"), 0o600); err != nil {
		return fmt.Errorf("disable Go telemetry in analysis directory: %w", err)
	}
	cmd.Env = append(cmd.Environ(), "TEST_TELEMETRY_DIR="+dir, "GOPROXY=off", "GONOPROXY=none", "GOSUMDB=off", "GOTOOLCHAIN=local",
		"GOFLAGS=-mod=readonly", "GOWORK=off", "CGO_ENABLED=0", "GOPACKAGESDRIVER=off", "GO111MODULE=on")
	if err = cmd.Run(); err != nil && cmd.Process != nil && ctx.Err() != nil {
		return errors.Join(err, drain(cmd.Process.Pid))
	}
	if err != nil && len(crash.b) > 0 {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(crash.b)))
	}
	return err
}

// prefix keeps the start of a crashing worker's stderr, where Go writes the panic value.
type prefix struct {
	b   []byte
	max int
}

func (p *prefix) Write(b []byte) (int, error) {
	p.b = append(p.b, b[:min(len(b), p.max-len(p.b))]...)
	return len(b), nil
}

func run(ctx context.Context, root string, req iface.Request) (out iface.Outcome, err error) {
	self, err := os.Executable()
	if err != nil {
		return out, err
	}
	if root == "" {
		root = os.TempDir()
	}
	control, lifetime, err := os.Pipe()
	if err != nil {
		return out, err
	}
	release := sync.OnceValue(lifetime.Close)
	defer func() { err = errors.Join(err, release()) }()
	cmd := exec.CommandContext(ctx, self) //nolint:gosec // private invocation of this executable
	cmd.Args = []string{ownerName(os.Getpid())}
	cmd.Dir = root
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.ExtraFiles = []*os.File{control}
	cmd.Cancel = release
	var diagnostic strings.Builder
	cmd.Stderr = &diagnostic
	request, err := cmd.StdinPipe()
	if err != nil {
		return out, errors.Join(err, control.Close())
	}
	reply, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if closeErr := control.Close(); err != nil {
		return out, errors.Join(err, closeErr, request.Close())
	} else if closeErr != nil {
		return out, errors.Join(closeErr, request.Close(), cmd.Wait())
	}
	defer func() {
		err = errors.Join(err, request.Close(), cmd.Wait(), ctx.Err())
		if err != nil {
			if diagnostic.Len() > 0 {
				err = errors.Join(errors.New(strings.TrimSpace(diagnostic.String())), err)
			}
			err = fmt.Errorf("offline Go analysis: %w", err)
		}
	}()
	var dir string
	if err = gob.NewDecoder(reply).Decode(&dir); err != nil {
		return out, err
	}
	in, err := prepareInput(ctx, dir, req)
	if err != nil {
		return out, err
	}
	if _, err = request.Write([]byte{1}); err != nil {
		return out, err
	}
	return exchange(request, reply, in, req.Emit)
}

func exchange(request io.Writer, reply io.Reader, in input, emit func(string, []iface.Extracted) bool) (iface.Outcome, error) {
	enc, dec := gob.NewEncoder(request), gob.NewDecoder(reply)
	err := enc.Encode(in)
	for err == nil {
		var msg packet
		if err = dec.Decode(&msg); err != nil {
			break
		}
		if msg.Failure != "" {
			return iface.Outcome{}, errors.New(msg.Failure)
		}
		if msg.Outcome != nil {
			return *msg.Outcome, nil
		}
		err = enc.Encode(emit(msg.Package, msg.Rows))
	}
	return iface.Outcome{}, err
}

func drain(group int) error {
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		err := syscall.Kill(-group, 0)
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		if err != nil {
			return err
		}
		time.Sleep(time.Millisecond)
	}
	return fmt.Errorf("analysis process group %d did not drain", group)
}
