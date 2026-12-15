// Package environments provides CLI commands for environments and templates.
package environments

import "github.com/Tencent/bk-env-governance/internal/cli/printer"

func envTableColumns() []printer.Column {
	return []printer.Column{
		{Field: "environmentId", Header: "ENV ID", Width: 0, Format: ""},
		{Field: "name", Header: "NAME", Width: 0, Format: ""},
		{Field: "displayName", Header: "DISPLAY NAME", Width: 0, Format: ""},
		{Field: "type", Header: "TYPE", Width: 0, Format: ""},
		{Field: "status", Header: "STATUS", Width: 0, Format: "status"},
		{Field: "componentSummary", Header: "COMPONENTS", Width: 0, Format: ""},
		{Field: "createdAt", Header: "AGE", Width: 0, Format: "age"},
	}
}

func envWideColumns() []printer.Column {
	return []printer.Column{
		{Field: "templateId", Header: "TEMPLATE", Width: 0, Format: ""},
		{Field: "description", Header: "DESCRIPTION", Width: 0, Format: ""},
	}
}

func envDescribeSections() []printer.DescribeSection {
	return []printer.DescribeSection{
		{
			Title: "Basic Info",
			Fields: []printer.DescribeField{
				{Label: "Name", Field: "name", Format: ""},
				{Label: "Display Name", Field: "displayName", Format: ""},
				{Label: "Type", Field: "type", Format: ""},
				{Label: "Status", Field: "status", Format: "status"},
				{Label: "Created", Field: "createdAt", Format: "age"},
				{Label: "Created By", Field: "createdBy", Format: ""},
			},
		},
		{
			Title: "Config",
			Fields: []printer.DescribeField{
				{Label: "Namespace", Field: "config.namespace", Format: ""},
				{Label: "Cluster ID", Field: "config.clusterId", Format: ""},
				{Label: "Region", Field: "config.region", Format: ""},
			},
		},
		{
			Title: "Statistics",
			Fields: []printer.DescribeField{
				{Label: "Total Components", Field: "statistics.totalComponents", Format: ""},
				{Label: "Running Components", Field: "statistics.runningComponents", Format: ""},
				{Label: "Failed Components", Field: "statistics.failedComponents", Format: ""},
			},
		},
	}
}

func envNumberingDescribeSection() printer.DescribeSection {
	return printer.DescribeSection{
		Title: "Numbering",
		Fields: []printer.DescribeField{
			{Label: "Status", Field: "numbering.status", Format: ""},
			{Label: "Requested Count", Field: "numbering.requested_count", Format: ""},
			{Label: "Primary Number", Field: "numbering.number", Format: ""},
			{Label: "Numbers", Field: "numbering.numbers", Format: ""},
		},
	}
}
