package tcaplus

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
)

func writeXMLTableFile(t *testing.T, name, body string) bkrepo.TableFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	content := `<?xml version="1.0" encoding="GBK" standalone="yes" ?>` + "\n" +
		`<metalib name="tcaplus_tb" tagsetversion="1" version="1">` + "\n" + body + "\n</metalib>\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return bkrepo.TableFile{Name: name, Format: "xml", SourceFile: name, LocalPath: path}
}

func TestLegacyListTables_OnlyOldDefinitionNeedsParams(t *testing.T) {
	// 测试场景：一个文件内同时有旧写法 List 表、新写法 List 表、两种写法并存的表和普通表。
	// 预期结果：只有「customattr 声明 LIST 且无 customattr2」的表返回最大元素数。
	file := writeXMLTableFile(t, "game.xml", `
  <struct name="OldList" version="1" primarykey="uin" customattr="TableType=LIST;ListNum=500">
    <entry name="uin" type="uint64"/>
  </struct>
  <struct name="NewList" version="1" primarykey="uin" customattr2="TableType=LIST;ListNum=300">
    <entry name="uin" type="uint64"/>
  </struct>
  <struct name="BothList" version="1" primarykey="uin" customattr="TableType=LIST;ListNum=100" customattr2="TableType=LIST;ListNum=100">
    <entry name="uin" type="uint64"/>
  </struct>
  <struct name="Plain" version="1" primarykey="uin">
    <entry name="uin" type="uint64"/>
  </struct>`)

	got, err := legacyListTables(file)

	require.NoError(t, err)
	assert.Equal(t, map[string]int64{"OldList": 500}, got)
}

func TestLegacyListTables_CaseAndSpacesTolerated(t *testing.T) {
	file := writeXMLTableFile(t, "item.xml", `
  <struct name="Item" version="1" primarykey="id" customattr=" tabletype = list ; ListNum = 1023 ">
    <entry name="id" type="uint32"/>
  </struct>`)

	got, err := legacyListTables(file)

	require.NoError(t, err)
	assert.Equal(t, map[string]int64{"Item": 1023}, got)
}

func TestLegacyListTables_GBKAttributes_ShouldParse(t *testing.T) {
	// 测试场景：表定义按 GBK 编码，desc 属性含中文（"等级" 的 GBK 字节）。
	// 预期结果：不因非 UTF-8 字节报错，仍能识别旧写法 List 表。
	gbkDesc := string([]byte{0xb5, 0xc8, 0xbc, 0xb6})
	file := writeXMLTableFile(t, "gbk.xml",
		`<struct name="Rank" version="1" primarykey="uin" desc="`+gbkDesc+`" customattr="TableType=LIST;ListNum=200">`+
			`<entry name="uin" type="uint64" desc="`+gbkDesc+`"/></struct>`)

	got, err := legacyListTables(file)

	require.NoError(t, err)
	assert.Equal(t, map[string]int64{"Rank": 200}, got)
}

func TestLegacyListTables_InvalidListNum_ShouldFail(t *testing.T) {
	// 测试场景：旧写法声明 LIST 但 ListNum 缺失或不是正整数。
	// 预期结果：返回参数错误，错误信息指明表名，避免建成普通表。
	cases := map[string]string{
		"missing":  `customattr="TableType=LIST"`,
		"zero":     `customattr="TableType=LIST;ListNum=0"`,
		"nonDigit": `customattr="TableType=LIST;ListNum=abc"`,
	}
	for name, attr := range cases {
		t.Run(name, func(t *testing.T) {
			file := writeXMLTableFile(t, "bad.xml",
				`<struct name="Bad" version="1" primarykey="id" `+attr+`><entry name="id" type="uint32"/></struct>`)

			_, err := legacyListTables(file)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "Bad")
			assert.Contains(t, err.Error(), "ListNum")
		})
	}
}

func TestLegacyListTables_NonXMLIsIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Item.proto")
	require.NoError(t, os.WriteFile(path, []byte("message Item { optional uint32 id = 1; }"), 0o600))

	got, err := legacyListTables(bkrepo.TableFile{Name: "Item", Format: "proto", LocalPath: path})

	require.NoError(t, err)
	assert.Empty(t, got)
}
