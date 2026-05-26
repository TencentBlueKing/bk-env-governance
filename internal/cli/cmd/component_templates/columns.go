// Package component_templates provides CLI commands for component templates.
package component_templates

import "github.com/Tencent/bk-env-governance/internal/cli/printer"

func componentTemplateTableColumns() []printer.Column {
	return []printer.Column{
		{Field: "templateId", Header: "TEMPLATE ID", Width: 0, Format: ""},
		{Field: "name", Header: "NAME", Width: 0, Format: ""},
		{Field: "displayName", Header: "DISPLAY NAME", Width: 0, Format: ""},
		{Field: "category", Header: "CATEGORY", Width: 0, Format: ""},
		{Field: "componentType", Header: "TYPE", Width: 0, Format: ""},
		{Field: "provider", Header: "PROVIDER", Width: 0, Format: ""},
		{Field: "status", Header: "STATUS", Width: 0, Format: "status"},
		{Field: "enabled", Header: "ENABLED", Width: 0, Format: ""},
	}
}

func componentTemplateWideColumns() []printer.Column {
	return []printer.Column{
		{Field: "version", Header: "VERSION", Width: 0, Format: ""},
		{Field: "description", Header: "DESCRIPTION", Width: 0, Format: ""},
	}
}

func componentTemplateDescribeSections() []printer.DescribeSection {
	return []printer.DescribeSection{
		{
			Title: "Basic Info",
			Fields: []printer.DescribeField{
				{Label: "Name", Field: "name", Format: ""},
				{Label: "Display Name", Field: "displayName", Format: ""},
				{Label: "Category", Field: "category", Format: ""},
				{Label: "Component Type", Field: "componentType", Format: ""},
				{Label: "Provider", Field: "provider", Format: ""},
				{Label: "Version", Field: "version", Format: ""},
				{Label: "Status", Field: "status", Format: "status"},
				{Label: "Enabled", Field: "enabled", Format: ""},
				{Label: "Description", Field: "description", Format: ""},
				{Label: "Created", Field: "createdAt", Format: "age"},
			},
		},
		{
			Title: "Lifecycle",
			Fields: []printer.DescribeField{
				{Label: "Created By", Field: "createdBy", Format: ""},
				{Label: "Updated At", Field: "updatedAt", Format: "age"},
				{Label: "Updated By", Field: "updatedBy", Format: ""},
			},
		},
	}
}
