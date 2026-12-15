package mysqldbm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestTemplate_DeclaresComponentLayerAccountsContractAndSubResourceType(t *testing.T) {
	p := New(&stubDBMClient{}, newTestLogger())
	tmpl := p.Template()
	require.NotNil(t, tmpl)

	assert.Equal(t, "component", tmpl.Layer)
	assert.Equal(t, "v1.1.0", tmpl.Version)

	require.Len(t, tmpl.SubResourceTypes, 1)
	accountSub := tmpl.SubResourceTypes[0]
	assert.Equal(t, "account", accountSub.Name)
	assert.Empty(t, accountSub.ParentTypes)
	subProps := accountSub.SpecSchema["properties"].(map[string]interface{})
	assert.Equal(t, "immutable", subProps["name"].(map[string]interface{})["x-update"])
	assert.Equal(t, "immutable", subProps["password"].(map[string]interface{})["x-update"])
	assert.Equal(t, "in_place", subProps["grants"].(map[string]interface{})["x-update"])

	require.Len(t, tmpl.PolicyContracts, 1)
	contract := tmpl.PolicyContracts[0]
	assert.Equal(t, "accounts", contract.Field)
	assert.Equal(t, []string{"name"}, contract.UniqueBy)
	assert.Equal(t, "account/{name}", contract.KeyFormat)
	assert.Equal(t, []string{"account"}, contract.SubResourceTypes)

	itemProps := contract.ItemSchema["properties"].(map[string]interface{})
	assert.Equal(t, false, contract.ItemSchema["additionalProperties"])
	assert.Contains(t, contract.ItemSchema["required"], "password")
	passwordField := itemProps["password"].(map[string]interface{})
	assert.Equal(t, true, passwordField["x-secret"])
	assert.Equal(t, "immutable", passwordField["x-update"])
	nameField := itemProps["name"].(map[string]interface{})
	assert.Equal(t, "^[A-Za-z_][A-Za-z0-9_]*$", nameField["pattern"])
	assert.Equal(t, "immutable", nameField["x-update"])
	assert.Equal(t, "forbid", nameField["x-ref"])
	grantsField := itemProps["grants"].(map[string]interface{})
	assert.Equal(t, "access_db", grantsField["x-key"])

	outProps := contract.OutputSchema["properties"].(map[string]interface{})
	assert.Contains(t, outProps, "user")
	assert.Equal(t, true, outProps["password"].(map[string]interface{})["x-secret"])

	// 集群规格字段标注 immutable，且生命周期包含 update
	managedDef := tmpl.InstanceTypes[types.InstanceTypeManaged]
	require.NotNil(t, managedDef)
	require.NotNil(t, managedDef.Lifecycle.Update)
	managedProps := managedDef.SpecSchema["properties"].(map[string]interface{})
	for fieldName, rawDef := range managedProps {
		fieldDef := rawDef.(map[string]interface{})
		assert.Equal(t, "immutable", fieldDef["x-update"], "managed field %s should be immutable", fieldName)
	}

	importedDef := tmpl.InstanceTypes[types.InstanceTypeImported]
	require.NotNil(t, importedDef)
	require.NotNil(t, importedDef.Lifecycle.Update)
	importedProps := importedDef.SpecSchema["properties"].(map[string]interface{})
	for fieldName, rawDef := range importedProps {
		fieldDef := rawDef.(map[string]interface{})
		assert.Equal(t, "immutable", fieldDef["x-update"], "imported field %s should be immutable", fieldName)
	}
}

func TestTemplate_AccountSourceIPsSchema(t *testing.T) {
	tmpl := New(&stubDBMClient{}, newTestLogger()).Template()
	itemProps := tmpl.PolicyContracts[0].ItemSchema["properties"].(map[string]interface{})
	require.Contains(t, itemProps, "source_ips")
	assert.NotContains(t, tmpl.PolicyContracts[0].ItemSchema["required"], "source_ips")

	subProps := tmpl.SubResourceTypes[0].SpecSchema["properties"].(map[string]interface{})
	require.Contains(t, subProps, "source_ips")
	assert.Equal(t, "in_place", subProps["source_ips"].(map[string]interface{})["x-update"])
}
