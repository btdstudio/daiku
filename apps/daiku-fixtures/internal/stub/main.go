// Command daiku-fixtures-stub is a scriptable fake daiku for the fixture runner's
// self-tests.
//
// Usage: daiku-fixtures-stub STEP [ARG]... [; STEP [ARG]...]...
//
// Steps run in order: print TEXT, eprint TEXT, printx TEXT (TEXT in the stdout_bytes
// escapes, printed as bytes), write PATH TEXT, writex PATH TEXT (likewise), mkdir PATH,
// cat PATH (prints the file), stamp PATH (writes today's date and the time to the
// file), now, today, pwd, env, commit SUBJECT (prints the new commit id), staged
// (prints the staged paths), sleep MS, exit CODE. With no exit, the stub exits 0.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/fixtures"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	var step []string
	flush := func() (int, bool) {
		if len(step) == 0 {
			return 0, false
		}
		s := step
		step = nil
		code, exit, err := runStep(s)
		if err != nil {
			fmt.Fprintf(os.Stderr, "stub: %s\n", err)
			return 2, true
		}
		return code, exit
	}
	for _, a := range args {
		if a == ";" {
			if code, exit := flush(); exit {
				return code
			}
			continue
		}
		step = append(step, a)
	}
	if code, exit := flush(); exit {
		return code
	}
	return 0
}

// runStep runs one step; exit is true when the stub should stop with code.
func runStep(step []string) (code int, exit bool, err error) {
	name, rest := step[0], step[1:]
	want := func(n int) error {
		if len(rest) != n {
			return fmt.Errorf("%s: want %d argument(s), got %d", name, n, len(rest))
		}
		return nil
	}
	switch name {
	case "print":
		if err := want(1); err != nil {
			return 0, false, err
		}
		fmt.Fprintln(os.Stdout, rest[0])
	case "eprint":
		if err := want(1); err != nil {
			return 0, false, err
		}
		fmt.Fprintln(os.Stderr, rest[0])
	case "printx":
		if err := want(1); err != nil {
			return 0, false, err
		}
		b, err := fixtures.Unescape(rest[0])
		if err != nil {
			return 0, false, err
		}
		if _, err := os.Stdout.Write(append(b, '\n')); err != nil {
			return 0, false, fmt.Errorf("printx: %s", err)
		}
	case "writex":
		if err := want(2); err != nil {
			return 0, false, err
		}
		b, err := fixtures.Unescape(rest[1])
		if err != nil {
			return 0, false, err
		}
		if err := os.WriteFile(rest[0], b, 0o666); err != nil {
			return 0, false, fmt.Errorf("writex: %s", err)
		}
	case "write":
		if err := want(2); err != nil {
			return 0, false, err
		}
		if dir := dirOf(rest[0]); dir != "" {
			if err := os.MkdirAll(dir, 0o777); err != nil {
				return 0, false, fmt.Errorf("write: %s", err)
			}
		}
		if err := os.WriteFile(rest[0], []byte(rest[1]), 0o666); err != nil {
			return 0, false, fmt.Errorf("write: %s", err)
		}
	case "mkdir":
		if err := want(1); err != nil {
			return 0, false, err
		}
		if err := os.MkdirAll(rest[0], 0o777); err != nil {
			return 0, false, fmt.Errorf("mkdir: %s", err)
		}
	case "cat":
		if err := want(1); err != nil {
			return 0, false, err
		}
		b, err := os.ReadFile(rest[0])
		if err != nil {
			return 0, false, fmt.Errorf("cat: %s", err)
		}
		os.Stdout.Write(b)
	case "stamp":
		if err := want(1); err != nil {
			return 0, false, err
		}
		secs, millis := now()
		date, clock := fixtures.Civil(secs)
		text := fmt.Sprintf("date %s\nat %sT%s.%03dZ\n", date, date, clock, millis)
		if err := os.WriteFile(rest[0], []byte(text), 0o666); err != nil {
			return 0, false, fmt.Errorf("stamp: %s", err)
		}
	case "now":
		if err := want(0); err != nil {
			return 0, false, err
		}
		secs, millis := now()
		date, clock := fixtures.Civil(secs)
		fmt.Printf("%sT%s.%03dZ\n", date, clock, millis)
	case "today":
		if err := want(0); err != nil {
			return 0, false, err
		}
		secs, _ := now()
		date, _ := fixtures.Civil(secs)
		fmt.Println(date)
	case "pwd":
		if err := want(0); err != nil {
			return 0, false, err
		}
		dir, err := os.Getwd()
		if err != nil {
			return 0, false, fmt.Errorf("pwd: %s", err)
		}
		fmt.Println(dir)
	case "env":
		if err := want(0); err != nil {
			return 0, false, err
		}
		type kv struct{ k, v string }
		var vars []kv
		for _, e := range os.Environ() {
			k, v, _ := strings.Cut(e, "=")
			vars = append(vars, kv{k, v})
		}
		sort.Slice(vars, func(i, j int) bool {
			if vars[i].k != vars[j].k {
				return vars[i].k < vars[j].k
			}
			return vars[i].v < vars[j].v
		})
		for _, e := range vars {
			fmt.Printf("%s=%s\n", e.k, e.v)
		}
	case "staged":
		if err := want(0); err != nil {
			return 0, false, err
		}
		out, err := git("diff", "--cached", "--name-only")
		if err != nil {
			return 0, false, err
		}
		fmt.Print(out)
	case "commit":
		if err := want(1); err != nil {
			return 0, false, err
		}
		if _, err := git("add", "-A"); err != nil {
			return 0, false, err
		}
		if _, err := git("commit", "-q", "-m", rest[0]); err != nil {
			return 0, false, err
		}
		out, err := git("rev-parse", "HEAD")
		if err != nil {
			return 0, false, err
		}
		fmt.Print(out)
	case "sleep":
		if err := want(1); err != nil {
			return 0, false, err
		}
		ms, perr := strconv.ParseUint(rest[0], 10, 64)
		if perr != nil {
			return 0, false, fmt.Errorf("sleep: bad ms %q", rest[0])
		}
		time.Sleep(time.Duration(ms) * time.Millisecond)
	case "exit":
		if err := want(1); err != nil {
			return 0, false, err
		}
		n, perr := strconv.ParseUint(rest[0], 10, 8)
		if perr != nil {
			return 0, false, fmt.Errorf("exit: bad code %q", rest[0])
		}
		return int(n), true, nil
	default:
		return 0, false, fmt.Errorf("unknown step %q", name)
	}
	return 0, false, nil
}

func dirOf(path string) string {
	i := strings.LastIndexAny(path, "/\\")
	if i <= 0 {
		return ""
	}
	return path[:i]
}

func git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s failed: %s", strings.Join(args, " "), err)
	}
	return string(out), nil
}

func now() (int64, int) {
	t := time.Now()
	return t.Unix(), t.Nanosecond() / 1_000_000
}
