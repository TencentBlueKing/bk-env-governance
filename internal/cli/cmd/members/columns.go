// Package members provides CLI commands for space members.
package members

import "github.com/Tencent/bk-env-governance/internal/cli/printer"

func memberTableColumns() []printer.Column {
	return []printer.Column{
		{Field: "userId", Header: "USER ID", Width: 0, Format: ""},
		{Field: "displayName", Header: "DISPLAY NAME", Width: 0, Format: ""},
		{Field: "role", Header: "ROLE", Width: 0, Format: ""},
		{Field: "status", Header: "STATUS", Width: 0, Format: "status"},
		{Field: "joinedAt", Header: "AGE", Width: 0, Format: "age"},
	}
}

func memberWideColumns() []printer.Column {
	return []printer.Column{}
}

func memberDescribeSections() []printer.DescribeSection {
	return []printer.DescribeSection{
		{
			Title: "Basic Info",
			Fields: []printer.DescribeField{
				{Label: "User ID", Field: "userId", Format: ""},
				{Label: "Display Name", Field: "displayName", Format: ""},
				{Label: "Role", Field: "role", Format: ""},
				{Label: "Status", Field: "status", Format: "status"},
				{Label: "Joined", Field: "joinedAt", Format: "age"},
			},
		},
		{
			Title: "Permissions",
			Fields: []printer.DescribeField{
				{Label: "Permissions", Field: "permissions", Format: ""},
			},
		},
	}
}
