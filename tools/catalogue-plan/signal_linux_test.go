//go:build linux

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("command interruption", func() {
	It("cancels the reached child and removes private capture files", func() {
		dir := GinkgoT().TempDir()
		binary := filepath.Join(dir, "planner")
		build := exec.Command("go", "build", "-o", binary, ".")
		b, e := build.CombinedOutput()
		Expect(e).NotTo(HaveOccurred(), string(b))
		fake := filepath.Join(dir, "bin")
		Expect(os.Mkdir(fake, 0755)).To(Succeed())
		marker := filepath.Join(dir, "child")
		script := "#!/bin/sh\necho $$ > " + marker + "\nexec /bin/sleep 60\n"
		Expect(os.WriteFile(filepath.Join(fake, "git"), []byte(script), 0755)).To(Succeed())
		root := filepath.Join(dir, "checkout")
		cache := filepath.Join(dir, "cache")
		temp := filepath.Join(dir, "temp")
		for _, d := range []string{root, cache, temp} {
			Expect(os.Mkdir(d, 0755)).To(Succeed())
		}
		cmd := exec.Command(binary, "-root", root, "-module-cache", cache, "-event", "manual-all", "-timeout", "1m")
		cmd.Env = append(os.Environ(), "PATH="+fake, "TMPDIR="+temp)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		Expect(cmd.Start()).To(Succeed())
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		finished := false
		defer func() {
			if !finished {
				_ = cmd.Process.Kill()
				<-done
			}
		}()
		var pid int
		Eventually(func() bool {
			data, err := os.ReadFile(marker)
			if err != nil || !strings.HasSuffix(string(data), "\n") {
				return false
			}
			value, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil || value <= 0 {
				return false
			}
			pid = value
			return true
		}, 10*time.Second, 20*time.Millisecond).Should(BeTrue())
		Expect(cmd.Process.Signal(os.Interrupt)).To(Succeed())
		var result error
		Eventually(done, 5*time.Second).Should(Receive(&result))
		finished = true
		Expect(result).To(HaveOccurred())
		Expect(stdout.String()).To(BeEmpty())
		Eventually(func() bool { return syscall.Kill(pid, 0) == syscall.ESRCH }, 5*time.Second, 20*time.Millisecond).Should(BeTrue())
		entries, e := os.ReadDir(temp)
		Expect(e).NotTo(HaveOccurred())
		Expect(entries).To(BeEmpty())
	})
})
