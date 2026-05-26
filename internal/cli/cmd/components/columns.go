// Package components provides CLI commands for component instances and templates.
package components

import "github.com/Tencent/bk-env-governance/internal/cli/printer"

func componentTableColumns() []printer.Column {
	return []printer.Column{
		{Field: "componentId", Header: "COMPONENT ID", Width: 0, Format: ""},
		{Field: "name", Header: "NAME", Width: 0, Format: ""},
		{Field: "displayName", Header: "DISPLAY NAME", Width: 0, Format: ""},
		{Field: "category", Header: "CATEGORY", Width: 0, Format: ""},
		{Field: "status", Header: "STATUS", Width: 0, Format: "status"},
		{Field: "healthStatus", Header: "HEALTH", Width: 0, Format: "status"},
		{Field: "componentType", Header: "TYPE", Width: 0, Format: ""},
	}
}

func componentWideColumns() []printer.Column {
	return []printer.Column{
		{Field: "templateId", Header: "TEMPLATE ID", Width: 0, Format: ""},
		{Field: "provider", Header: "PROVIDER", Width: 0, Format: ""},
		{Field: "instanceType", Header: "INSTANCE TYPE", Width: 0, Format: ""},
	}
}

func componentDescribeSections() []printer.DescribeSection {
	return []printer.DescribeSection{
		{
			Title: "Basic Info",
			Fields: []printer.DescribeField{
				{Label: "Component ID", Field: "componentId", Format: ""},
				{Label: "Name", Field: "name", Format: ""},
				{Label: "Display Name", Field: "displayName", Format: ""},
				{Label: "Category", Field: "category", Format: ""},
				{Label: "Component Type", Field: "componentType", Format: ""},
				{Label: "Provider", Field: "provider", Format: ""},
				{Label: "Instance Type", Field: "instanceType", Format: ""},
				{Label: "Status", Field: "status", Format: "status"},
				{Label: "Health Status", Field: "healthStatus", Format: "status"},
				{Label: "Created", Field: "createdAt", Format: "age"},
			},
		},
		{
			Title: "Config",
			Fields: []printer.DescribeField{
				{Label: "Template ID", Field: "templateId", Format: ""},
				{Label: "Template Version", Field: "templateVersion", Format: ""},
			},
		},
	}
}
