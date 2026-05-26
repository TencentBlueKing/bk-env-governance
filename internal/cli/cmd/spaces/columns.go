// Package spaces provides CLI commands for spaces.
package spaces

import "github.com/Tencent/bk-env-governance/internal/cli/printer"

func spaceTableColumns() []printer.Column {
	return []printer.Column{
		{Field: "spaceId", Header: "SPACE ID", Width: 0, Format: ""},
		{Field: "name", Header: "NAME", Width: 0, Format: ""},
		{Field: "displayName", Header: "DISPLAY NAME", Width: 0, Format: ""},
		{Field: "statistics.environmentCount", Header: "ENVS", Width: 0, Format: ""},
		{Field: "status", Header: "STATUS", Width: 0, Format: "status"},
		{Field: "createdAt", Header: "AGE", Width: 0, Format: "age"},
	}
}

func spaceWideColumns() []printer.Column {
	return []printer.Column{
		{Field: "owner", Header: "OWNER", Width: 0, Format: ""},
		{Field: "description", Header: "DESCRIPTION", Width: 0, Format: ""},
	}
}

func spaceDescribeSections() []printer.DescribeSection {
	return []printer.DescribeSection{
		{
			Title: "Basic Info",
			Fields: []printer.DescribeField{
				{Label: "Space ID", Field: "spaceId", Format: ""},
				{Label: "Name", Field: "name", Format: ""},
				{Label: "Display Name", Field: "displayName", Format: ""},
				{Label: "Status", Field: "status", Format: "status"},
				{Label: "Created", Field: "createdAt", Format: "age"},
			},
		},
		{
			Title: "Quota",
			Fields: []printer.DescribeField{
				{Label: "Max Environments", Field: "quota.maxEnvironments", Format: ""},
				{Label: "Max Components", Field: "quota.maxComponents", Format: ""},
				{Label: "Max Members", Field: "quota.maxMembers", Format: ""},
			},
		},
	}
}
