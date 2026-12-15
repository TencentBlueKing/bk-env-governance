package configsets

import "github.com/Tencent/bk-env-governance/internal/cli/printer"

func tableColumns() []printer.Column {
	return []printer.Column{
		{Field: "name", Header: "NAME"},
		{Field: "displayName", Header: "DISPLAY NAME"},
		{Field: "fileCount", Header: "FILES"},
		{Field: "referenceCount", Header: "REFS"},
		{Field: "updatedAt", Header: "AGE", Format: "age"},
	}
}

func wideColumns() []printer.Column {
	return []printer.Column{
		{Field: "configSetId", Header: "ID"},
		{Field: "updatedBy", Header: "UPDATED BY"},
	}
}

func describeSections() []printer.DescribeSection {
	return []printer.DescribeSection{
		{
			Title: "Basic Info",
			Fields: []printer.DescribeField{
				{Label: "ID", Field: "configSetId"},
				{Label: "Name", Field: "name"},
				{Label: "Display Name", Field: "displayName"},
				{Label: "Description", Field: "description"},
				{Label: "Memo", Field: "memo"},
				{Label: "Updated By", Field: "updatedBy"},
				{Label: "Updated", Field: "updatedAt", Format: "age"},
			},
		},
		{
			Title: "Files",
			Fields: []printer.DescribeField{
				{Label: "Files", Field: "fileNames"},
				{Label: "Total Bytes", Field: "totalBytes"},
			},
		},
		{
			Title: "References",
			Fields: []printer.DescribeField{
				{Label: "Count", Field: "referenceCount"},
				{Label: "Referenced By", Field: "references"},
			},
		},
	}
}
