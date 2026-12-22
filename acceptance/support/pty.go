//go:build darwin

package support

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// startOnTerminal starts cmd as the leader of a session on a new terminal and returns the terminal's other end.
// Closing that ends a pending read.
func startOnTerminal(cmd *exec.Cmd, columns, rows uint16) (*os.File, error) {
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if err = unix.SetNonblock(fd, true); err != nil {
		return nil, errors.Join(err, unix.Close(fd))
	}
	device := os.NewFile(uintptr(fd), "/dev/ptmx")
	if err = startOn(device, cmd, columns, rows); err != nil {
		return nil, errors.Join(err, device.Close())
	}
	return device, nil
}

func startOn(device *os.File, cmd *exec.Cmd, columns, rows uint16) error {
	var name [128]byte // the size that TIOCPTYGNAME fills
	for _, call := range []struct {
		argument unsafe.Pointer
		request  uintptr
	}{
		{request: unix.TIOCPTYGRANT},
		{request: unix.TIOCPTYUNLK},
		{request: unix.TIOCPTYGNAME, argument: unsafe.Pointer(&name[0])}, //nolint:gosec // The call fills name, whose size it knows.
	} {
		if err := control(device, func(fd uintptr) error {
			if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, call.request, uintptr(call.argument)); errno != 0 {
				return errno
			}
			return nil
		}); err != nil {
			return err
		}
	}
	terminal, err := os.OpenFile(unix.ByteSliceToString(name[:]), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return err
	}
	if err = resize(device, columns, rows); err != nil {
		return errors.Join(err, terminal.Close())
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	return errors.Join(cmd.Start(), terminal.Close())
}

func resize(device *os.File, columns, rows uint16) error {
	return control(device, func(fd uintptr) error {
		return unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{Col: columns, Row: rows})
	})
}

func control(device *os.File, call func(fd uintptr) error) error {
	conn, err := device.SyscallConn()
	if err != nil {
		return err
	}
	var failed error
	err = conn.Control(func(fd uintptr) { failed = call(fd) })
	return errors.Join(err, failed)
}
