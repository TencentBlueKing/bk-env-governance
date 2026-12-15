// Package spaces provides CLI commands for spaces.
package spaces

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/resource"
)

func newCreateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "space",
		Aliases: []string{"spaces", "sp"},
		Short:   "Create a new space",
		Long: `Create a new space from flags or a YAML file.

You can specify fields using individual flags, or provide a YAML file with -f.
When using -f, field flags are not allowed (except global flags like --space).`,
		Example: `# Create via flags
bkenv create space --name my-space --display-name "My Space" --bk-biz-id 2001

# Create team space with explicit managers and bound BCS project
bkenv create space --name my-space --display-name "My Space" --bk-biz-id 2001 \
  --type team --managers alice,bob --bcs-project-code my-bcs-proj

# Create via YAML file
bkenv create space -f space.yaml

# Create via stdin
cat <<EOF | bkenv create space -f -
name: my-space
displayName: My Space
description: A development space
bkBizId: 2001
EOF
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			body, err := resource.ReadFileOrFlags(cmd, func() (map[string]interface{}, error) {
				return collectSpacesCreateFlags(cmd)
			})
			if err != nil {
				return err
			}
			if err := defaultSpaceManagers(body, cfg.Token); err != nil {
				return err
			}

			jsonBody, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("marshaling request body: %w", err)
			}

			spaceClient, err := apiClient.SpaceClient()
			if err != nil {
				return fmt.Errorf("creating typed space client: %w", err)
			}

			resp, err := spaceClient.SpaceServiceCreateSpaceWithBody(
				cmd.Context(),
				"application/json",
				bytes.NewReader(jsonBody),
			)
			if err != nil {
				return fmt.Errorf("creating space: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			if data != nil {
				return cmdutil.SimplePrinter(cmd).PrintSingle(data, nil)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "space created successfully.\n")
			return nil
		},
	}

	cmd.Flags().StringP("file", "f", "", "path to YAML file (- for stdin)")
	cmd.Flags().String("name", "", "Space name")
	cmd.Flags().String("display-name", "", "Display name")
	cmd.Flags().String("description", "", "Space description")
	cmd.Flags().Int32("bk-biz-id", 0, "CMDB business ID (required)")
	cmd.Flags().String("type", "", "Space type: team or personal")
	cmd.Flags().StringSlice("managers", nil, "Space manager usernames (comma-separated or repeatable)")
	cmd.Flags().String(
		"bcs-project-source", "",
		"BCS project source: bind or create (defaults to bind when --bcs-project-code is set)",
	)
	cmd.Flags().String("bcs-project-code", "", "BCS container project code")
	cmd.Flags().String("bcs-project-name", "", "BCS container project display name (optional, for create)")

	return cmd
}

func collectSpacesCreateFlags(cmd *cobra.Command) (map[string]interface{}, error) {
	body := make(map[string]interface{})
	if v, _ := cmd.Flags().GetString("name"); v != "" {
		body["name"] = v
	} else {
		return nil, fmt.Errorf("--name is required")
	}
	if v, _ := cmd.Flags().GetString("display-name"); v != "" {
		body["displayName"] = v
	}
	if v, _ := cmd.Flags().GetString("description"); v != "" {
		body["description"] = v
	}
	if v, _ := cmd.Flags().GetInt32("bk-biz-id"); v > 0 {
		body["bkBizId"] = v
	} else {
		return nil, fmt.Errorf("--bk-biz-id is required and must be greater than 0")
	}
	if spaceType, _ := cmd.Flags().GetString("type"); strings.TrimSpace(spaceType) != "" {
		normalized := strings.ToLower(strings.TrimSpace(spaceType))
		if normalized != "team" && normalized != "personal" {
			return nil, fmt.Errorf("invalid --type %q: must be team or personal", spaceType)
		}
		body["labels"] = map[string]string{"type": normalized}
	}
	if rawManagers, _ := cmd.Flags().GetStringSlice("managers"); len(rawManagers) > 0 {
		managers := normalizeManagers(rawManagers)
		if len(managers) > 0 {
			body["managers"] = managers
		}
	}
	bcsProject, err := collectBcsProjectFlags(cmd)
	if err != nil {
		return nil, err
	}
	if bcsProject != nil {
		body["bcsProject"] = bcsProject
	}
	return body, nil
}

func normalizeManagers(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	result := make([]string, 0, len(raw))
	for _, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, name)
	}
	return result
}

func collectBcsProjectFlags(cmd *cobra.Command) (map[string]interface{}, error) {
	source, _ := cmd.Flags().GetString("bcs-project-source")
	code, _ := cmd.Flags().GetString("bcs-project-code")
	name, _ := cmd.Flags().GetString("bcs-project-name")
	source = strings.ToLower(strings.TrimSpace(source))
	code = strings.TrimSpace(code)
	name = strings.TrimSpace(name)

	if source == "" && code == "" && name == "" {
		return nil, nil
	}
	if source == "" {
		source = "bind"
	}
	if source != "bind" && source != "create" {
		return nil, fmt.Errorf("invalid --bcs-project-source %q: must be bind or create", source)
	}
	if code == "" {
		return nil, fmt.Errorf("--bcs-project-code is required when specifying BCS project")
	}
	spec := map[string]interface{}{
		"sourceType":  source,
		"projectCode": code,
	}
	if name != "" {
		spec["projectName"] = name
	}
	return spec, nil
}

func defaultSpaceManagers(body map[string]interface{}, token string) error {
	if hasSpaceManagers(body) {
		return nil
	}
	username := usernameFromBearerToken(token)
	if username == "" {
		return fmt.Errorf("cannot determine current user from token")
	}
	body["managers"] = []string{username}
	return nil
}

func hasSpaceManagers(body map[string]interface{}) bool {
	raw, ok := body["managers"]
	if !ok || raw == nil {
		return false
	}
	switch values := raw.(type) {
	case []string:
		for _, username := range values {
			if strings.TrimSpace(username) != "" {
				return true
			}
		}
	case []interface{}:
		for _, item := range values {
			username, ok := item.(string)
			if ok && strings.TrimSpace(username) != "" {
				return true
			}
		}
	}
	return false
}

func usernameFromBearerToken(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Username string `json:"username"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	if strings.TrimSpace(claims.Username) == "" {
		return ""
	}
	return claims.Username
}
