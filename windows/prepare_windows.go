package main

import (
	"context"
	"github.com/Microsoft/go-winio"
	"net"
	"os/exec"
	"syscall"
	"unsafe"
)

func prepare(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

func attach(c *exec.Cmd) func() {
	k := syscall.NewLazyDLL("kernel32.dll")
	job, _, _ := k.NewProc("CreateJobObjectW").Call(0, 0)
	if job == 0 {
		return func() {}
	}
	closeJob := func() { syscall.CloseHandle(syscall.Handle(job)) }
	var info [144]byte
	info[9] = 0x20
	ok, _, _ := k.NewProc("SetInformationJobObject").Call(job, 9, uintptr(unsafe.Pointer(&info[0])), uintptr(len(info)))
	if ok == 0 {
		closeJob()
		return func() {}
	}
	h, err := syscall.OpenProcess(0x101, false, uint32(c.Process.Pid))
	if err == nil {
		defer syscall.CloseHandle(h)
		k.NewProc("AssignProcessToJobObject").Call(job, uintptr(h))
	}
	return closeJob
}

func pipeDial(ctx context.Context, _, _ string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, `\\.\pipe\verge-mihomo`)
}
