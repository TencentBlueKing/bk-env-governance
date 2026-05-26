// Package members provides CLI commands for space members.
package members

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
		Use:     "member",
		Aliases: []string{"members"},
		Short:   "Create a new member",
		Long: `Create a new member from flags or a YAML file.

You can specify fields using individual flags, or provide a YAML file with -f.
When using -f, field flags are not allowed (except global flags like --space).`,
		Example: `# Add a member with flags
bkenv create member --space space-abc123 --user-id user-abc123 --role developer

# Add a member from a YAML file
bkenv create member --space space-abc123 -f member.yaml

# Add a member from stdin
cat <<EOF | bkenv create member --space space-abc123 -f -
userId: user-abc123
role: developer
EOF
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "members")
			if err != nil {
				return err
			}

			body, err := resource.ReadFileOrFlags(cmd, func() (map[string]interface{}, error) {
				return collectCreateFlags(cmd)
			})
			if err != nil {
				return err
			}

			jsonBody, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("marshaling request body: %w", err)
			}

			memberClient, err := apiClient.MemberClient()
			if err != nil {
				return fmt.Errorf("creating typed member client: %w", err)
			}

			resp, err := memberClient.MemberServiceAddMemberWithBody(
				cmd.Context(),
				space,
				"application/json",
				bytes.NewReader(jsonBody),
			)
			if err != nil {
				return fmt.Errorf("adding member: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			return cmdutil.PrintResult(cmd, data, "member", "", "created")
		},
	}

	cmd.Flags().StringP("file", "f", "", "path to YAML file (- for stdin)")
	cmd.Flags().String("user-id", "", "User ID to add")
	cmd.Flags().String("role", "", "Member role")

	return cmd
}

func collectCreateFlags(cmd *cobra.Command) (map[string]interface{}, error) {
	body := make(map[string]interface{})
	if v, _ := cmd.Flags().GetString("user-id"); v != "" {
		body["userId"] = v
	} else {
		return nil, fmt.Errorf("--user-id is required")
	}
	if v, _ := cmd.Flags().GetString("role"); v != "" {
		body["role"] = v
	} else {
		return nil, fmt.Errorf("--role is required")
	}
	return body, nil
}
