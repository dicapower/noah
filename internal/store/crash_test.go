package store

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dicapower/noah/internal/memory"
)

// TestAcknowledgedSavesSurviveKill is the contract behind save receipts: if a
// save printed a receipt, the note is in the database even when the process is
// killed straight afterwards. The child saves notes in a loop and prints
// "id receipt" only after Save returned; the parent kills it at once.
func TestAcknowledgedSavesSurviveKill(t *testing.T) {
	if os.Getenv("NOAH_CRASH_CHILD") == "1" {
		crashChild()
		return
	}
	if testing.Short() {
		t.Skip("spawns a process")
	}
	path := t.TempDir() + "/crash.db"
	cmd := exec.Command(os.Args[0], "-test.run=TestAcknowledgedSavesSurviveKill")
	cmd.Env = append(os.Environ(), "NOAH_CRASH_CHILD=1", "NOAH_CRASH_DB="+path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	type receipt struct {
		id int64
		fp string
	}
	var acked []receipt
	sc := bufio.NewScanner(stdout)
	deadline := time.After(20 * time.Second)
	lines := make(chan string)
	go func() {
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
loop:
	for len(acked) < 150 {
		select {
		case l, ok := <-lines:
			if !ok {
				break loop
			}
			f := strings.Fields(l)
			if len(f) == 3 && f[0] == "ack" {
				id, _ := strconv.ParseInt(f[1], 10, 64)
				acked = append(acked, receipt{id, f[2]})
			}
		case <-deadline:
			break loop
		}
	}
	_ = cmd.Process.Kill() // no cleanup, no Close, no checkpoint
	_ = cmd.Wait()
	if len(acked) < 20 {
		t.Fatalf("child acknowledged only %d saves; the test did not exercise anything", len(acked))
	}

	s, err := Open(path, Options{})
	if err != nil {
		t.Fatalf("reopen after kill: %v", err)
	}
	defer s.Close()
	lost := 0
	for _, a := range acked {
		r, err := s.Verify(context.Background(), a.id, a.fp)
		if err != nil || !r.Match {
			lost++
		}
	}
	if lost > 0 {
		t.Fatalf("%d of %d acknowledged saves were lost after the process was killed", lost, len(acked))
	}
	t.Logf("%d acknowledged saves, 0 lost", len(acked))
}

func crashChild() {
	s, err := Open(os.Getenv("NOAH_CRASH_DB"), Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for i := 0; ; i++ {
		r, err := s.Save(context.Background(), memory.Input{
			Space: "crash", Content: fmt.Sprintf("note number %d about retries and backoff", i), Trust: memory.TrustAgent,
		})
		if err != nil {
			os.Exit(1)
		}
		fmt.Printf("ack %d %s\n", r.Memory.ID, memory.Fingerprint(r.Memory.Content))
	}
}
