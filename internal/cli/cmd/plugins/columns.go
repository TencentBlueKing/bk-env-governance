// Package plugins provides CLI commands for plugin management.
package plugins

import "github.com/Tencent/bk-env-governance/internal/cli/printer"

func pluginTableColumns() []printer.Column {
	return []printer.Column{
		{Field: "name", Header: "NAME", Width: 0, Format: ""},
		{Field: "displayName", Header: "DISPLAY NAME", Width: 0, Format: ""},
		{Field: "status", Header: "STATUS", Width: 0, Format: "status"},
		{Field: "enabled", Header: "ENABLED", Width: 0, Format: ""},
		{Field: "version", Header: "VERSION", Width: 0, Format: ""},
		{Field: "createdAt", Header: "AGE", Width: 0, Format: "age"},
	}
}

func pluginWideColumns() []printer.Column {
	return []printer.Column{}
}

func pluginDescribeSections() []printer.DescribeSection {
	return []printer.DescribeSection{
		{
			Title: "Basic Info",
			Fields: []printer.DescribeField{
				{Label: "Name", Field: "name", Format: ""},
				{Label: "Display Name", Field: "displayName", Format: ""},
				{Label: "Status", Field: "status", Format: "status"},
				{Label: "Enabled", Field: "enabled", Format: ""},
				{Label: "Version", Field: "version", Format: ""},
				{Label: "Created", Field: "createdAt", Format: "age"},
				{Label: "Updated", Field: "updatedAt", Format: "age"},
			},
		},
		{
			Title:  "Capabilities",
			Fields: []printer.DescribeField{},
		},
	}
}
