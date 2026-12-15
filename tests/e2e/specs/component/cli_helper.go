package component

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const cliBuildVersion = "e2e-hook"

var (
	cliBuildOnce sync.Once
	cliBuildErr  error
)

// CLIRequest describes one isolated invocation of the real bkenv binary.
type CLIRequest struct {
	Server string
	Token  string
	Space  string
	Args   []string
	YAML   []byte
}

// CLIResult keeps the observable subprocess result without exposing credentials.
type CLIResult struct {
	Stdout         string
	Stderr         string
	ExitCode       int
	Duration       time.Duration
	WorkDir        string
	HomeDir        string
	YAMLPath       string
	YAMLMode       os.FileMode
	BeforeSnapshot map[string]CLIFileSnapshot
	AfterSnapshot  map[string]CLIFileSnapshot
}

// CLIFileSnapshot captures one isolated workspace entry before cleanup.
type CLIFileSnapshot struct {
	Mode    os.FileMode
	Content string
}

// RunCLI builds bkenv through Makefile and executes it in an isolated home directory.
func RunCLI(ctx context.Context, request CLIRequest) (CLIResult, error) {
	root := cliProjectRoot()
	cliBuildOnce.Do(func() {
		cmd := exec.CommandContext(ctx, "make", "cli-build", "VERSION="+cliBuildVersion)
		cmd.Dir = root
		var output bytes.Buffer
		cmd.Stdout = &output
		cmd.Stderr = &output
		if err := cmd.Run(); err != nil {
			cliBuildErr = fmt.Errorf("build bkenv through Makefile: %w: %s", err, output.String())
		}
	})
	if cliBuildErr != nil {
		return CLIResult{}, cliBuildErr
	}
	if err := ctx.Err(); err != nil {
		return CLIResult{}, err
	}

	workDir, err := os.MkdirTemp("", "bkenv-e2e-cli-*")
	if err != nil {
		return CLIResult{}, fmt.Errorf("create CLI work directory: %w", err)
	}
	defer os.RemoveAll(workDir)

	homeDir := filepath.Join(workDir, "home")
	if err := os.Mkdir(homeDir, 0o700); err != nil {
		return CLIResult{}, fmt.Errorf("create isolated HOME: %w", err)
	}

	result := CLIResult{
		ExitCode: -1,
		WorkDir:  workDir,
		HomeDir:  homeDir,
	}
	args := append([]string(nil), request.Args...)
	if request.YAML != nil {
		result.YAMLPath = filepath.Join(workDir, "resource.yaml")
		if err := os.WriteFile(result.YAMLPath, request.YAML, 0o600); err != nil {
			return result, fmt.Errorf("write CLI YAML: %w", err)
		}
		info, err := os.Stat(result.YAMLPath)
		if err != nil {
			return result, fmt.Errorf("stat CLI YAML: %w", err)
		}
		result.YAMLMode = info.Mode()
		args = append(args, "-f", result.YAMLPath)
	}

	binary := filepath.Join(root, "build", cliBuildVersion, "bkenv")
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = workDir
	cmd.Env = isolatedCLIEnv(homeDir, request)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	result.BeforeSnapshot, err = snapshotCLIWorkspace(workDir)
	if err != nil {
		return result, err
	}
	started := time.Now()
	runErr := cmd.Run()
	result.Duration = time.Since(started)
	result.Stdout = sanitizeCLIOutput(stdout.String(), request.Token)
	result.Stderr = sanitizeCLIOutput(stderr.String(), request.Token)
	result.AfterSnapshot, err = snapshotCLIWorkspace(workDir)
	if err != nil {
		return result, err
	}
	if runErr == nil {
		result.ExitCode = 0
		return result, nil
	}

	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		result.ExitCode = exitErr.ExitCode()
		return result, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return result, ctxErr
	}
	return result, fmt.Errorf("execute bkenv: %w", runErr)
}

func cliProjectRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
}

func isolatedCLIEnv(home string, request CLIRequest) []string {
	env := make([]string, 0, len(os.Environ())+4)
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		switch key {
		case "HOME", "BKENV_SERVER", "BKENV_TOKEN", "BKENV_SPACE", "BKENV_CONFIG":
			continue
		default:
			env = append(env, item)
		}
	}
	env = append(env,
		"HOME="+home,
		"BKENV_SERVER="+request.Server,
		"BKENV_TOKEN="+request.Token,
		"BKENV_SPACE="+request.Space,
	)
	return env
}

func sanitizeCLIOutput(value, token string) string {
	if token == "" {
		return value
	}
	return strings.ReplaceAll(value, token, "******")
}

func snapshotCLIWorkspace(root string) (map[string]CLIFileSnapshot, error) {
	snapshot := make(map[string]CLIFileSnapshot)
	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		entry := CLIFileSnapshot{Mode: info.Mode()}
		if info.Mode().IsRegular() {
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			entry.Content = string(content)
		}
		snapshot[relative] = entry
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("snapshot isolated CLI workspace: %w", err)
	}
	return snapshot, nil
}
