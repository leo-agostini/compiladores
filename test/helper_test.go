package test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func repoRoot() string {
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Dir(filepath.Dir(thisFile))
}

var compilerPath string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	buildDir, err := os.MkdirTemp("", "compiladores-test-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "temp: %v\n", err)
		return 1
	}
	defer os.RemoveAll(buildDir)
	compilerPath = filepath.Join(buildDir, "compiladores")
	build := exec.Command("go", "build", "-o", compilerPath, ".")
	build.Dir = repoRoot()
	if output, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go build: %v\n%s", err, output)
		return 1
	}
	return m.Run()
}

func runSource(t *testing.T, code string) (stdout, stderr string, exitCode int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "prog.clt")
	if err := os.WriteFile(path, []byte(code), 0644); err != nil {
		t.Fatal(err)
	}
	return runFile(t, path)
}

func runFile(t *testing.T, path string) (stdout, stderr string, exitCode int) {
	t.Helper()
	command := exec.Command(compilerPath, path)
	var outBuf, errBuf bytes.Buffer
	command.Stdout = &outBuf
	command.Stderr = &errBuf
	err := command.Run()
	if err == nil {
		return outBuf.String(), errBuf.String(), 0
	}
	exitError, isExit := err.(*exec.ExitError)
	if !isExit {
		t.Fatalf("executar compilador: %v\n%s", err, errBuf.String())
	}
	return outBuf.String(), errBuf.String(), exitError.ExitCode()
}

func tacFromSource(t *testing.T, code string) string {
	t.Helper()
	stdout, stderr, exitCode := runSource(t, code)
	if exitCode != 0 {
		t.Fatalf("compilador saiu %d\n%s", exitCode, stderr)
	}
	return tacSection(stdout)
}

func assemblyFromSource(t *testing.T, code string) string {
	t.Helper()
	stdout, stderr, exitCode := runSource(t, code)
	if exitCode != 0 {
		t.Fatalf("compilador saiu %d\n%s", exitCode, stderr)
	}
	return assemblySection(stdout)
}

func tacSection(stdout string) string {
	rest := afterHeader(stdout, "Codigo de tres enderecos:\n")
	if index := strings.Index(rest, "\nAssembly:\n"); index >= 0 {
		return rest[:index]
	}
	return rest
}

func assemblySection(stdout string) string {
	return afterHeader(stdout, "Assembly:\n")
}

func symbolTableSection(stdout string) string {
	rest := afterHeader(stdout, "Tabela de simbolos:\n")
	if index := strings.Index(rest, "\nCodigo de tres enderecos:"); index >= 0 {
		return rest[:index]
	}
	return rest
}

func afterHeader(text, header string) string {
	index := strings.Index(text, header)
	if index < 0 {
		return ""
	}
	return text[index+len(header):]
}

var (
	positionSuffix = regexp.MustCompile(`\s+\d+:\d+$`)
	scopeSuffix    = regexp.MustCompile(`\s+(global|local \([^)]+\)|aninhado(?: \([^)]+\))?)$`)
	nameAndKind    = regexp.MustCompile(`^(\S+)\s+(funcao|parametro|variavel)\s+(.+)$`)
)

func tableKeys(table string) map[string]bool {
	keys := map[string]bool{}
	lines := strings.Split(strings.TrimSpace(table), "\n")
	if len(lines) <= 1 {
		return keys
	}
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		line = positionSuffix.ReplaceAllString(line, "")
		scopeMatch := scopeSuffix.FindStringSubmatchIndex(line)
		if scopeMatch == nil {
			continue
		}
		scope := strings.TrimSpace(line[scopeMatch[2]:scopeMatch[3]])
		rest := strings.TrimSpace(line[:scopeMatch[0]])
		parts := nameAndKind.FindStringSubmatch(rest)
		if parts == nil {
			continue
		}
		keys[fmt.Sprintf("%s %s %s %s", parts[1], parts[2], strings.TrimSpace(parts[3]), scope)] = true
	}
	return keys
}

func semanticMessages(stderr string) []string {
	var messages []string
	for _, line := range strings.Split(stderr, "\n") {
		line = strings.TrimSpace(line)
		index := strings.Index(line, "linha ")
		if index < 0 {
			continue
		}
		messages = append(messages, line[index:])
	}
	return messages
}
