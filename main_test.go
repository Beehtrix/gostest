package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("GOSTEST_RUN_MAIN") == "1" {
		main()
	}
	os.Exit(m.Run())
}

func hangUp(t *testing.T, sleep string, wrap ...string) (exitCode, referencePID int) {
	t.Helper()
	dir := t.TempDir()
	docker := "#!/bin/sh\nif [ \"$1\" = image ]; then echo sha256:fake; fi\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0o755); err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(dir, "pid")
	args := append(wrap, os.Args[0], "--engine", "docker", "--no-cache", "--no-auto-install", "--workdir", dir,
		"-d", "alpine", "echo $$ > pid.tmp && mv pid.tmp pid; exec sleep "+sleep)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "GOSTEST_RUN_MAIN=1", "GOSTEST_CACHE_DIR="+dir, "PATH="+dir+":"+os.Getenv("PATH"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	for deadline := time.Now().Add(10 * time.Second); referencePID == 0; time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(pidFile); err == nil {
			referencePID, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
		if time.Now().After(deadline) {
			t.Fatal("the reference run did not start")
		}
	}
	pid := referencePID
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if err := cmd.Process.Signal(syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	return cmd.ProcessState.ExitCode(), referencePID
}

func TestHangupInterruptsTheRun(t *testing.T) {
	code, pid := hangUp(t, "30")
	if code != 130 {
		t.Errorf("exit code %d, want 130", code)
	}
	if err := syscall.Kill(pid, 0); err != syscall.ESRCH {
		t.Errorf("the reference command is still running: %v", err)
	}
}

func TestIgnoredHangupStaysIgnored(t *testing.T) {
	if code, _ := hangUp(t, "1", "/bin/sh", "-c", `trap "" HUP; exec "$@"`, "sh"); code != 0 {
		t.Errorf("exit code %d, want 0", code)
	}
}
