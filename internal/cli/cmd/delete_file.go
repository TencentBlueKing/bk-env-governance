package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	envapi "github.com/Tencent/bk-env-governance/internal/apiclient/environment"
	"github.com/Tencent/bk-env-governance/internal/cli/cmd/environments"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

const maxDeleteYAMLBytes = 4 * 1024 * 1024

type deleteManifest struct {
	Version  string `yaml:"version"`
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
}

// configureDeleteFileMode mounts top-level `bkenv delete -f` on the delete verb.
func configureDeleteFileMode(deleteCmd *cobra.Command) {
	deleteCmd.Flags().StringP("file", "f", "", "path to Environment Manifest (- for stdin)")
	deleteCmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")
	deleteCmd.Flags().Bool("wait", false, "wait until environment is deleted or task fails")
	deleteCmd.Flags().Bool("dry-run", false, "preview teardown without making changes")
	deleteCmd.Flags().Duration("timeout", environments.DestroyWaitTimeout, "maximum time to wait with --wait")

	deleteCmd.RunE = func(cmd *cobra.Command, args []string) error {
		filePath, _ := cmd.Flags().GetString("file")
		if strings.TrimSpace(filePath) == "" {
			return fmt.Errorf("delete requires a resource subcommand or -f/--file")
		}
		if len(args) > 0 {
			return fmt.Errorf("unexpected arguments with -f/--file: %v", args)
		}
		return runDeleteFromFile(cmd, filePath)
	}
}

func runDeleteFromFile(cmd *cobra.Command, filePath string) error {
	yamlContent, err := readDeleteYAML(cmd.InOrStdin(), filePath)
	if err != nil {
		return err
	}
	manifest, err := parseDeleteManifest(yamlContent)
	if err != nil {
		return err
	}

	cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
	if err != nil {
		return err
	}
	space, err := cmdutil.RequireSpace(cmd, cfg, "environments")
	if err != nil {
		return err
	}

	ec, err := apiClient.EnvironmentClient()
	if err != nil {
		return fmt.Errorf("creating typed environment client: %w", err)
	}

	envID, envName, err := resolveEnvironmentByName(cmd, ec, space, manifest.Metadata.Name)
	if err != nil {
		return err
	}

	dryRun, _ := cmd.Flags().GetBool("dry-run")
	yes, _ := cmd.Flags().GetBool("yes")
	wait, _ := cmd.Flags().GetBool("wait")
	timeout, _ := cmd.Flags().GetDuration("timeout")
	if dryRun {
		wait = false
	}

	return environments.RunDestroyEnvironment(cmd, ec, apiClient, space, envID, envName, dryRun, yes, wait, timeout)
}

func readDeleteYAML(stdin io.Reader, path string) (string, error) {
	var reader io.Reader
	if path == "-" {
		reader = stdin
	} else {
		opened, err := os.Open(path)
		if err != nil {
			return "", fmt.Errorf("reading YAML file %s: %w", path, err)
		}
		defer func() { _ = opened.Close() }()
		reader = opened
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxDeleteYAMLBytes+1))
	if err != nil {
		return "", fmt.Errorf("reading YAML: %w", err)
	}
	if len(data) > maxDeleteYAMLBytes {
		return "", fmt.Errorf("YAML exceeds the 4 MiB limit")
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", fmt.Errorf("empty YAML content")
	}
	return string(data), nil
}

func parseDeleteManifest(yamlContent string) (*deleteManifest, error) {
	var manifest deleteManifest
	if err := yaml.Unmarshal([]byte(yamlContent), &manifest); err != nil {
		return nil, fmt.Errorf("parsing YAML: %w", err)
	}
	if strings.TrimSpace(manifest.Version) == "" {
		return nil, fmt.Errorf("manifest version is required")
	}
	if manifest.Kind != "Environment" {
		return nil, fmt.Errorf("unsupported kind %q, expected Environment", manifest.Kind)
	}
	if strings.TrimSpace(manifest.Metadata.Name) == "" {
		return nil, fmt.Errorf("metadata.name is required")
	}
	return &manifest, nil
}

func resolveEnvironmentByName(
	cmd *cobra.Command,
	ec *envapi.Client,
	spaceID, name string,
) (envID, envName string, err error) {
	keyword := name
	resp, err := ec.EnvironmentServiceListEnvironments(
		cmd.Context(),
		spaceID,
		&envapi.EnvironmentServiceListEnvironmentsParams{Keyword: &keyword},
	)
	if err != nil {
		return "", "", fmt.Errorf("listing environments: %w", err)
	}
	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return "", "", err
	}
	rawItems := data["environments"]
	if rawItems == nil {
		rawItems = data["items"]
	}
	items, _ := rawItems.([]interface{})
	var matches []map[string]interface{}
	for _, item := range items {
		m, _ := item.(map[string]interface{})
		if m == nil {
			continue
		}
		if fmt.Sprint(m["name"]) == name {
			matches = append(matches, m)
		}
	}
	if len(matches) == 0 {
		return "", "", fmt.Errorf("environment %q not found in space %s", name, spaceID)
	}
	if len(matches) > 1 {
		return "", "", fmt.Errorf("multiple environments named %q found; refine metadata.name", name)
	}
	id := fmt.Sprint(matches[0]["environmentId"])
	if id == "" || id == "<nil>" {
		id = fmt.Sprint(matches[0]["id"])
	}
	if id == "" || id == "<nil>" {
		return "", "", fmt.Errorf("environment %q has empty id", name)
	}
	return id, name, nil
}
