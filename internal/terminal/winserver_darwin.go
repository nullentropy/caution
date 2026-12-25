package terminal

import (
	"errors"

	"golang.org/x/sys/unix"
)

func watchWindowServer(lost func()) {
	if pid := processNamed("WindowServer"); pid != 0 {
		watchExit(pid, lost)
	}
}

func processNamed(name string) int {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return 0
	}
	for _, p := range procs {
		if unix.ByteSliceToString(p.Proc.P_comm[:]) == name {
			return int(p.Proc.P_pid)
		}
	}
	return 0
}

func watchExit(pid int, lost func()) {
	kq, err := unix.Kqueue()
	if err != nil {
		return
	}
	ev := unix.Kevent_t{Fflags: unix.NOTE_EXIT}
	unix.SetKevent(&ev, pid, unix.EVFILT_PROC, unix.EV_ADD|unix.EV_ONESHOT)
	if _, err := unix.Kevent(kq, []unix.Kevent_t{ev}, nil, nil); err != nil {
		unix.Close(kq)
		if errors.Is(err, unix.ESRCH) {
			go lost()
		}
		return
	}
	go func() {
		defer unix.Close(kq)
		out := make([]unix.Kevent_t, 1)
		for {
			n, err := unix.Kevent(kq, nil, out, nil)
			if errors.Is(err, unix.EINTR) {
				continue
			}
			if err == nil && n > 0 {
				lost()
			}
			return
		}
	}()
}
