// Command dev runs the development tasks of the repository the same way on
// Linux, Windows and macOS, locally and in CI.
//
//	go run ./tools/dev check        format, lint, generated-code drift, tests, web
//	go run ./tools/dev generate     regenerate code from the SQL and the API contract
//	go run ./tools/dev test         Go tests
//	go run ./tools/dev build        web build embedded into bin/sorraa
//	go run ./tools/dev hooks        install the git hooks
//
// It must be run from the repository root.
package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const toolsModfile = "tools/tools.mod"

// generated lists what `generate` writes; `check` fails when regenerating
// changes any of it.
var generated = []string{
	"internal/store/sqlcgen",
	"internal/api/apigen/api.gen.go",
	"web/src/api/schema.d.ts",
}

// commitSubject is the Conventional Commits subject line the project uses.
var commitSubject = regexp.MustCompile(
	`^(feat|fix|refactor|perf|test|docs|build|ci|chore)(\([a-z0-9/-]+\))?!?: \S.{0,71}$`)

func main() {
	tasks := map[string]func(args []string) error{
		"check":      func([]string) error { return check() },
		"generate":   func([]string) error { return generate() },
		"test":       func([]string) error { return test() },
		"lint":       func([]string) error { return lint() },
		"build":      func([]string) error { return build() },
		"hooks":      func([]string) error { return run("git", "config", "core.hooksPath", ".githooks") },
		"pre-commit": func([]string) error { return preCommit() },
		"commit-msg": commitMsg,
	}

	if len(os.Args) < 2 || tasks[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/dev <check|generate|test|lint|build|hooks>")
		os.Exit(2)
	}
	if _, err := os.Stat("go.mod"); err != nil {
		fmt.Fprintln(os.Stderr, "dev: run from the repository root")
		os.Exit(2)
	}
	if err := tasks[os.Args[1]](os.Args[2:]); err != nil {
		fmt.Fprintf(os.Stderr, "\ndev %s: FAILED: %v\n", os.Args[1], err)
		os.Exit(1)
	}
	fmt.Printf("\ndev %s: ok\n", os.Args[1])
}

func check() error {
	steps := []struct {
		name string
		fn   func() error
	}{
		{"generated code is up to date", generatedIsCurrent},
		{"go mod tidy leaves go.mod unchanged", modIsTidy},
		{"lint", lint},
		{"go tests", test},
		{"web", web},
	}
	for _, step := range steps {
		fmt.Printf("\n== %s\n", step.name)
		if err := step.fn(); err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
	}

	return nil
}

func generate() error {
	if err := run("go", "generate", "./..."); err != nil {
		return err
	}

	return runIn("web", npm(), "run", "generate")
}

func generatedIsCurrent() error {
	before, err := digest(generated)
	if err != nil {
		return err
	}
	if err := generate(); err != nil {
		return err
	}
	after, err := digest(generated)
	if err != nil {
		return err
	}
	if before != after {
		return errors.New("generated code was stale; it has been regenerated, review and commit it")
	}

	return nil
}

func modIsTidy() error {
	return run("go", "mod", "tidy", "-diff")
}

func lint() error {
	return run("go", "tool", "-modfile="+toolsModfile, "golangci-lint", "run", "./...")
}

func test() error {
	args := []string{"test"}
	if hasRaceDetector() {
		args = append(args, "-race")
	} else {
		fmt.Println("note: no C toolchain here, running without the race detector (CI runs with it)")
	}

	return run("go", append(args, "./...")...)
}

func web() error {
	if _, err := os.Stat("web/node_modules"); err != nil {
		return errors.New("web dependencies are missing: run `npm ci` in web/")
	}
	for _, script := range []string{"lint", "typecheck", "test", "build"} {
		if err := runIn("web", npm(), "run", script); err != nil {
			return err
		}
	}

	return nil
}

// build embeds a fresh web build into the binary.
func build() error {
	if err := runIn("web", npm(), "run", "build"); err != nil {
		return err
	}
	const embedDir = "internal/webui/dist"
	if err := os.RemoveAll(embedDir); err != nil {
		return err
	}
	if err := os.CopyFS(embedDir, os.DirFS("web/dist")); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(embedDir, ".gitkeep"), nil, 0o644); err != nil {
		return err
	}
	out := "bin/sorraa"
	if runtime.GOOS == "windows" {
		out += ".exe"
	}

	return run("go", "build", "-trimpath", "-o", out, "./cmd/sorraa")
}

// preCommit keeps a commit fast to make: formatting of the staged Go files
// and a build. The full check runs in CI.
func preCommit() error {
	staged, err := exec.Command("git", "diff", "--cached", "--name-only", "--diff-filter=ACM", "--", "*.go").Output()
	if err != nil {
		return fmt.Errorf("list staged files: %w", err)
	}
	files := strings.Fields(string(staged))
	if len(files) == 0 {
		return nil
	}
	unformatted, err := exec.Command("gofmt", append([]string{"-l"}, files...)...).Output()
	if err != nil {
		return fmt.Errorf("gofmt: %w", err)
	}
	if len(bytes.TrimSpace(unformatted)) > 0 {
		return fmt.Errorf("not gofmt-clean:\n%s", unformatted)
	}

	return run("go", "build", "./...")
}

func commitMsg(args []string) error {
	if len(args) != 1 {
		return errors.New("commit-msg: expected the path of the message file")
	}
	message, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	subject, _, _ := strings.Cut(string(message), "\n")
	subject = strings.TrimRight(subject, "\r")
	if strings.HasPrefix(subject, "Merge ") || strings.HasPrefix(subject, "Revert ") {
		return nil
	}
	if !commitSubject.MatchString(subject) {
		return fmt.Errorf("subject %q is not a Conventional Commit: <type>(<scope>): <summary>, 72 characters at most", subject)
	}

	return nil
}

func hasRaceDetector() bool {
	out, err := exec.Command("go", "env", "CGO_ENABLED", "CC").Output()
	if err != nil {
		return false
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 || fields[0] != "1" {
		return false
	}
	_, err = exec.LookPath(fields[1])

	return err == nil
}

func npm() string {
	if runtime.GOOS == "windows" {
		return "npm.cmd"
	}

	return "npm"
}

func run(name string, args ...string) error {
	return runIn(".", name, args...)
}

func runIn(dir, name string, args ...string) error {
	fmt.Printf("$ %s %s\n", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}

	return nil
}

// digest hashes the content of the given files and directories.
func digest(paths []string) (string, error) {
	hash := sha256.New()
	for _, root := range paths {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}

				return err
			}
			if entry.IsDir() {
				return nil
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			// Line endings are normalised so that a checkout with CRLF
			// does not look stale.
			hash.Write([]byte(filepath.ToSlash(path) + "\n"))
			hash.Write(bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n")))

			return nil
		})
		if err != nil {
			return "", fmt.Errorf("hash %s: %w", root, err)
		}
	}

	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}
