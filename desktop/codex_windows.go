package main

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func platformCodex(ctx context.Context, path string, args ...string) *exec.Cmd {
	var c *exec.Cmd
	if strings.HasSuffix(strings.ToLower(path), ".cmd") || strings.HasSuffix(strings.ToLower(path), ".bat") {
		// The resolved launcher path is passed as data, never interpolated into a script.
		script := "$ErrorActionPreference='Stop'; & $env:AI_DOCTOR_CODEX"
		for _, arg := range args {
			script += " '" + strings.ReplaceAll(arg, "'", "''") + "'"
		}
		c = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script+"; exit $LASTEXITCODE")
		c.Env = append(c.Environ(), "AI_DOCTOR_CODEX="+path)
	} else {
		c = exec.CommandContext(ctx, path, args...)
	}
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return c
}
func hideWindow(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

func configureCancellation(cmd *exec.Cmd) {
	hideWindow(cmd)
	cmd.Cancel = func() error {
		killer := exec.Command("taskkill.exe", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
		hideWindow(killer)
		return killer.Run()
	}
	cmd.WaitDelay = 2 * time.Second
}

// A Job Object closes the entire backend process tree when the operation ends.
func manageChild(cmd *exec.Cmd) (func(), error) {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	job, _, e := kernel.NewProc("CreateJobObjectW").Call(0, 0)
	if job == 0 {
		return nil, fmt.Errorf("create job: %v", e)
	}
	closeJob := func() { syscall.CloseHandle(syscall.Handle(job)) }
	type basicLimits struct {
		ProcessTime, JobTime           int64
		Flags                          uint32
		MinWorkingSet, MaxWorkingSet   uintptr
		ActiveProcessLimit             uint32
		Affinity                       uintptr
		PriorityClass, SchedulingClass uint32
	}
	type extendedLimits struct {
		Basic                                                      basicLimits
		Counters                                                   [6]uint64
		ProcessMemory, JobMemory, PeakProcessMemory, PeakJobMemory uintptr
	}
	limits := extendedLimits{}
	limits.Basic.Flags = 0x2000
	ok, _, e := kernel.NewProc("SetInformationJobObject").Call(job, 9, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
	if ok == 0 {
		closeJob()
		return nil, fmt.Errorf("set job limits: %v", e)
	}
	process, e := syscall.OpenProcess(0x101, false, uint32(cmd.Process.Pid))
	if e != nil {
		closeJob()
		return nil, e
	}
	defer syscall.CloseHandle(process)
	ok, _, e = kernel.NewProc("AssignProcessToJobObject").Call(job, uintptr(process))
	if ok == 0 {
		closeJob()
		return nil, fmt.Errorf("assign backend job: %v", e)
	}
	return closeJob, nil
}
