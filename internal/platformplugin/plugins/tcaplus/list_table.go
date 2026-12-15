package tcaplus

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// omsTableTypeList 是 apply-add-table 中 List 表的 table_type 取值。
const omsTableTypeList = 1

// legacyListTables 返回 XML 表定义中「旧写法 customattr 声明 LIST、且未声明 customattr2」的表及其 ListNum。
//
// OMS 只按 customattr2 自动识别 List 表；旧写法必须在建表请求中显式传 table_type 与 table_maxnum，
// 否则会被建成普通表。新写法再传参数，与文件冲突时 OMS 会返回 102，因此只对旧写法补参数。
func legacyListTables(file bkrepo.TableFile) (map[string]int64, error) {
	if !strings.EqualFold(file.Format, "xml") {
		return nil, nil
	}
	f, err := os.Open(file.LocalPath)
	if err != nil {
		return nil, fmt.Errorf("open tcaplus schema file %s: %w", file.SourceFile, err)
	}
	defer f.Close()

	// 表定义常为 GBK 编码（desc 等属性含中文），且不一定声明 encoding；
	// 只需读取 ASCII 属性，因此先把非 ASCII 字节替换掉，避免解析器报 invalid UTF-8。
	decoder := xml.NewDecoder(asciiOnlyReader{r: f})
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }

	result := map[string]int64{}
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return result, nil
		}
		if err != nil {
			return nil, fmt.Errorf("parse tcaplus schema file %s: %w", file.SourceFile, err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "struct" {
			continue
		}
		var name, customAttr, customAttr2 string
		for _, attr := range start.Attr {
			switch attr.Name.Local {
			case "name":
				name = attr.Value
			case "customattr":
				customAttr = attr.Value
			case "customattr2":
				customAttr2 = attr.Value
			}
		}
		if strings.TrimSpace(customAttr2) != "" {
			continue
		}
		attrs := parseCustomAttr(customAttr)
		if !strings.EqualFold(attrs["tabletype"], "list") {
			continue
		}
		listNum, err := strconv.ParseInt(attrs["listnum"], 10, 64)
		if err != nil || listNum <= 0 {
			return nil, types.ErrValidation("schema_source",
				fmt.Sprintf("table %s in %s declares TableType=LIST but ListNum is not a positive integer",
					name, file.SourceFile))
		}
		result[name] = listNum
	}
}

type asciiOnlyReader struct {
	r io.Reader
}

func (a asciiOnlyReader) Read(p []byte) (int, error) {
	n, err := a.r.Read(p)
	for i := 0; i < n; i++ {
		if p[i] >= 0x80 {
			p[i] = '?'
		}
	}
	return n, err
}

// parseCustomAttr 把 "TableType=LIST;ListNum=500" 解析为小写键的映射。
func parseCustomAttr(raw string) map[string]string {
	result := map[string]string{}
	for _, part := range strings.Split(raw, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		result[strings.ToLower(strings.TrimSpace(key))] = strings.TrimSpace(value)
	}
	return result
}
