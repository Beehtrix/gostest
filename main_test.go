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

// start runs gostest with a stand-in docker script and returns once the
// reference command, which sleeps, is running.
func start(t *testing.T, dir, docker, sleep string, flags []string, wrap ...string) (cmd *exec.Cmd, referencePID int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0o755); err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(dir, "pid")
	args := append(wrap, os.Args[0], "--engine", "docker", "--no-cache", "--no-auto-install", "--workdir", dir, "-d", "alpine")
	args = append(append(args, flags...), "echo $$ > pid.tmp && mv pid.tmp pid; exec sleep "+sleep)
	cmd = exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "GOSTEST_RUN_MAIN=1", "GOSTEST_CACHE_DIR="+dir, "PATH="+dir+":"+os.Getenv("PATH"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	return cmd, waitPID(t, pidFile)
}

// waitPID waits for a script to write its process ID to file, and kills
// that process when the test ends.
func waitPID(t *testing.T, file string) (pid int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); pid == 0; time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(file); err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s was not written", file)
		}
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	return pid
}

const fakeDocker = "#!/bin/sh\nif [ \"$1\" = image ]; then echo sha256:fake; fi\n"

func hangUp(t *testing.T, sleep string, wrap ...string) (exitCode, referencePID int) {
	t.Helper()
	cmd, referencePID := start(t, t.TempDir(), fakeDocker, sleep, nil, wrap...)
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

func TestSecondInterruptEndsTheShutdown(t *testing.T) {
	dir := t.TempDir()
	// Removing the image during cleanup takes long.
	docker := "#!/bin/sh\nif [ \"$2\" = rm ]; then echo $$ > " + dir + "/rm.tmp && mv " + dir + "/rm.tmp " + dir + "/rm; exec sleep 30; fi\n" +
		strings.TrimPrefix(fakeDocker, "#!/bin/sh\n")
	cmd, _ := start(t, dir, docker, "30", []string{"--cleanup", "-p", "curl"})
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	waitPID(t, filepath.Join(dir, "rm"))

	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the second interrupt was ignored")
	}
}
