// Package spaces provides CLI commands for spaces.
package spaces

import (
	"bytes"
	"encoding/json"
	"fmt"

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
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			body, err := resource.ReadFileOrFlags(cmd, func() (map[string]interface{}, error) {
				return collectSpacesCreateFlags(cmd)
			})
			if err != nil {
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
	return body, nil
}
