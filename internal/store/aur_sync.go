// aur_sync.go 实现 AUR 同步单包写入语义（包名推断、字段解析、upsert_one、包名合并）。
package store

import (
	"encoding/json"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// DetectPackageDefaults 根据包名后缀推断包类型、检查器类型及标记。
func DetectPackageDefaults(pkgname string) (model.PackageType, model.CheckerType, bool, bool) {
	switch {
	case hasSuffix(pkgname, "-git"):
		return model.PackageGit, model.CheckerGitHubAPI, true, false
	case hasSuffix(pkgname, "-bin"):
		return model.PackageBinary, model.CheckerGitHubAPI, false, true
	case hasSuffix(pkgname, "-appimage"):
		return model.PackageAppImage, model.CheckerGitHubAPI, false, true
	default:
		return model.PackageCompiled, model.CheckerGitHubTags, false, false
	}
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

// AurParsedFields 是从 AUR JSON 提取的通用字段集合。
type AurParsedFields struct {
	Desc        *string
	Version     *string
	URL         *string
	LastMod     *int64
	LicenseSPDX *string
	Depends     *string
	MakeDepends *string
	OptDepends  *string
	OutOfDate   *bool
}

func stringField(data map[string]any, key string) *string {
	if v, ok := data[key].(string); ok {
		return &v
	}
	return nil
}

func jsonArrayField(data map[string]any, key string) *string {
	arr, ok := data[key].([]any)
	if !ok {
		return nil
	}
	b, err := json.Marshal(arr)
	if err != nil {
		return nil
	}
	s := string(b)
	return &s
}

func intField(data map[string]any, key string) *int64 {
	switch v := data[key].(type) {
	case float64:
		n := int64(v)
		return &n
	case int64:
		n := v
		return &n
	case int:
		n := int64(v)
		return &n
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return nil
		}
		return &n
	default:
		return nil
	}
}

// ParseAurFields 从 AUR JSON 对象提取通用字段。
func ParseAurFields(data map[string]any) AurParsedFields {
	out := AurParsedFields{
		Desc:        stringField(data, "Description"),
		Version:     stringField(data, "Version"),
		URL:         stringField(data, "URL"),
		LastMod:     intField(data, "LastModified"),
		LicenseSPDX: jsonArrayField(data, "License"),
		Depends:     jsonArrayField(data, "Depends"),
		MakeDepends: jsonArrayField(data, "MakeDepends"),
		OptDepends:  jsonArrayField(data, "OptDepends"),
	}
	if v := intField(data, "OutOfDate"); v != nil {
		flagged := *v != 0
		out.OutOfDate = &flagged
	}
	return out
}

// MergePkgnames 合并本地包名集合与维护者包名列表（并集去重）。
func MergePkgnames(local map[string]struct{}, maintained []string) []string {
	merged := make(map[string]struct{}, len(local)+len(maintained))
	for name := range local {
		merged[name] = struct{}{}
	}
	for _, name := range maintained {
		merged[name] = struct{}{}
	}
	out := make([]string, 0, len(merged))
	for name := range merged {
		out = append(out, name)
	}
	return out
}

// UpsertOne 将单个 AUR 包写入数据库（存在则更新非上游字段，不存在则新建且上游留空）。
// 返回 true 表示新建，false 表示更新。
func (s *Store) UpsertOne(pkgname string, data map[string]any) (bool, error) {
	f := ParseAurFields(data)
	pkgType, checkerType, checkTest, checkBinary := DetectPackageDefaults(pkgname)
	flagged := f.OutOfDate != nil && *f.OutOfDate

	sw := &model.SoftwareInfo{
		Pkgname:           pkgname,
		PackageTypeID:     pkgType,
		CheckerTypeID:     checkerType,
		CheckTestVersions: checkTest,
		CheckBinaryFiles:  checkBinary,
		AutoCheckEnabled:  true,
	}
	sid, created, err := s.UpsertSoftwareFromAur(sw)
	if err != nil {
		return false, err
	}
	aurInfo := &model.AurInfo{
		SoftwareID:    sid,
		Pkgdesc:       f.Desc,
		AurVersion:    f.Version,
		LicenseID:     f.LicenseSPDX,
		LastUpdated:   f.LastMod,
		Depends:       f.Depends,
		MakeDepends:   f.MakeDepends,
		OptDepends:    f.OptDepends,
		OutOfDate:     f.OutOfDate,
		LastSyncError: nil,
	}
	if err := s.UpsertAurInfo(aurInfo); err != nil {
		return created, err
	}
	// 重算 is_outdated（失败不影响同步结果，与旧版一致）
	_ = s.RecomputeOutdatedFromAur(sid, aurInfo.AurVersion, flagged, pkgname)
	return created, nil
}
