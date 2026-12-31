// sync.go 实现 AUR 同步链路（全量同步、按维护者同步、仅更新 AUR 信息、搜索与导入）。
package service

import (
	"context"
	"fmt"
	"net/http"
	"sort"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/aur"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/logging"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// SyncService 封装 AUR 数据同步操作。
type SyncService struct {
	Store         *store.Store
	Client        *http.Client
	BatchSize     int
	BatchInterval int
	UseArchive    bool
	Username      string
	PackagesDir   string
	// OnProgress 可选逐包进度回调（同步长任务）。
	OnProgress func(current, total int, pkgname, message string)
}

// stageKey 是保存阶段进度回调的上下文键。
type stageKey struct{}

// WithStage 返回携带阶段进度回调的上下文；多个并行同步任务各自持有独立回调互不干扰。
func WithStage(ctx context.Context, fn func(frac float64, message string)) context.Context {
	return context.WithValue(ctx, stageKey{}, fn)
}

// stage 汇报阶段进度：优先使用上下文中的回调。
func (s *SyncService) stage(ctx context.Context, frac float64, message string) {
	if fn, ok := ctx.Value(stageKey{}).(func(float64, string)); ok && fn != nil {
		fn(frac, message)
	}
}

// NewSyncService 创建同步服务并从 settings 读取批量与归档配置。
func NewSyncService(st *store.Store) *SyncService {
	s := &SyncService{
		Store:         st,
		Client:        httpclient.Shared(),
		BatchSize:     aurBatchSize(st),
		BatchInterval: aurBatchInterval(st),
		UseArchive:    aurUseArchive(st),
	}
	if v, ok := st.GetSettingValue("aur_username"); ok {
		s.Username = v
	}
	if v, ok := st.GetSettingValue("aur_packages_dir"); ok {
		s.PackagesDir = v
	}
	return s
}

// SyncFromAurResult 汇总全量同步结果。
type SyncFromAurResult struct {
	Synced  int      `json:"synced"`
	Created int      `json:"created"`
	Failed  int      `json:"failed"`
	Errors  []string `json:"errors,omitempty"`
}

// fetchAurData 批量拉取 AUR 包数据（归档优先，自动降级 RPC）。
func (s *SyncService) fetchAurData(ctx context.Context, pkgnames []string) []map[string]any {
	if len(pkgnames) == 0 {
		return nil
	}
	rows, err := aur.GetPackagesInfoSmart(ctx, s.Client, pkgnames, s.BatchSize, s.BatchInterval, s.UseArchive)
	if err != nil {
		logging.Warnf("sync", "拉取 AUR 元数据失败：%v", err)
		return nil
	}
	return rows
}

// upsertProgress 在批量写入阶段按百分比节流汇报进度与任务文字。
func (s *SyncService) upsertProgress(ctx context.Context, done, total int, fracBase, fracSpan float64, name string) {
	if total <= 0 {
		return
	}
	last := done == total
	step := total / 20
	if step < 1 {
		step = 1
	}
	if !last && done%step != 0 {
		return
	}
	frac := fracBase + fracSpan*float64(done)/float64(total)
	s.stage(ctx, frac, fmt.Sprintf("写入 AUR 数据 %d/%d：%s", done, total, name))
}

// upsertPkgnames 将给定包名列表批量同步写入数据库，返回结果统计。
func (s *SyncService) upsertPkgnames(ctx context.Context, pkgnames []string) *SyncFromAurResult {
	res := &SyncFromAurResult{}
	sort.Strings(pkgnames)
	total := len(pkgnames)
	logging.Infof("sync", "开始同步 AUR 数据：共 %d 个包（归档优先=%v，批次大小=%d）", total, s.UseArchive, s.BatchSize)
	s.stage(ctx, 0.02, fmt.Sprintf("拉取 AUR 元数据（共 %d 个包）…", total))
	rows := s.fetchAurData(ctx, pkgnames)
	byName := make(map[string]map[string]any, len(rows))
	for _, r := range rows {
		if name, ok := r["Name"].(string); ok && name != "" {
			byName[name] = r
		}
	}
	logging.Infof("sync", "AUR 元数据拉取完成：请求 %d 个包，返回 %d 条，开始写入数据库", total, len(byName))
	s.stage(ctx, 0.4, fmt.Sprintf("写入 AUR 数据（0/%d）…", total))
	// 归档可能只返回部分包，缺失的用 RPC 单包补齐。
	for i, name := range pkgnames {
		if s.OnProgress != nil {
			s.OnProgress(i+1, total, name, "同步 AUR 信息")
		}
		s.upsertProgress(ctx, i+1, total, 0.4, 0.6, name)
		data, ok := byName[name]
		if !ok {
			res.Failed++
			res.Errors = append(res.Errors, name+": 未获取到 AUR 数据")
			logging.Warnf("sync", "同步软件包 %s 失败：未获取到 AUR 数据", name)
			continue
		}
		created, err := s.Store.UpsertOne(name, data)
		if err != nil {
			res.Failed++
			res.Errors = append(res.Errors, name+": "+err.Error())
			logging.Warnf("sync", "同步软件包 %s 失败：%v", name, err)
			continue
		}
		res.Synced++
		action := "更新"
		if created {
			res.Created++
			action = "新增"
		}
		logging.Debugf("sync", "同步软件包 %s 成功：%s", name, action)
	}
	logging.Infof("sync", "AUR 数据同步完成：共 %d 个包，成功 %d（新增 %d），失败 %d", total, res.Synced, res.Created, res.Failed)
	return res
}

// SyncFromAur 全量对齐：本地已有包 ∪ 维护者名下包（用户名空则仅本地）。
func (s *SyncService) SyncFromAur(ctx context.Context) (*SyncFromAurResult, error) {
	all, err := s.Store.GetAllSoftware()
	if err != nil {
		return nil, err
	}
	local := make(map[string]struct{}, len(all))
	for _, sw := range all {
		local[sw.Pkgname] = struct{}{}
	}
	var maintained []string
	if s.Username != "" {
		logging.Infof("sync", "拉取维护者 %s 名下的 AUR 包列表", s.Username)
		packages, err := aur.FetchPackagesByUser(ctx, s.Client, s.Username)
		if err != nil {
			// 维护者包拉取失败时仍同步本地包，并记录失败原因。
			logging.Warnf("sync", "维护者包拉取失败：%v，仅同步本地已登记的包", err)
			res := s.upsertPkgnames(ctx, keysOf(local))
			res.Failed++
			res.Errors = append(res.Errors, "维护者包拉取失败: "+err.Error())
			return res, nil
		}
		for _, p := range packages {
			maintained = append(maintained, p.Pkgname)
		}
		logging.Infof("sync", "维护者 %s 名下共 %d 个包", s.Username, len(maintained))
	}
	return s.upsertPkgnames(ctx, store.MergePkgnames(local, maintained)), nil
}

func keysOf(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// SyncPackagesByMaintainer 仅同步指定维护者的全部包（含共同维护）。
func (s *SyncService) SyncPackagesByMaintainer(ctx context.Context, username string) (*SyncFromAurResult, error) {
	if username == "" {
		username = s.Username
	}
	if username == "" {
		return &SyncFromAurResult{}, nil
	}
	packages, err := aur.FetchPackagesByUser(ctx, s.Client, username)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(packages))
	for _, p := range packages {
		names = append(names, p.Pkgname)
	}
	logging.Infof("sync", "按维护者 %s 同步 AUR: 共 %d 个包", username, len(names))
	return s.upsertPkgnames(ctx, names), nil
}

// UpdateAurInfoResult 汇总仅更新 aur_info 的结果。
type UpdateAurInfoResult struct {
	Updated int `json:"updated"`
	Failed  int `json:"failed"`
}

// UpdateAurInfo 只更新 aur_info 表（不改 software_info 配置字段），并重算 is_outdated。
func (s *SyncService) UpdateAurInfo(ctx context.Context, pkgnames []string) (*UpdateAurInfoResult, error) {
	all, err := s.Store.GetAllSoftware()
	if err != nil {
		return nil, err
	}
	byName := make(map[string]model.SoftwareInfo, len(all))
	for _, sw := range all {
		byName[sw.Pkgname] = sw
	}
	targets := pkgnames
	if len(targets) == 0 {
		targets = make([]string, 0, len(all))
		for _, sw := range all {
			targets = append(targets, sw.Pkgname)
		}
	}
	logging.Infof("sync", "开始更新 AUR 信息：共 %d 个包", len(targets))
	s.stage(ctx, 0.05, fmt.Sprintf("拉取 AUR 信息（共 %d 个包）…", len(targets)))
	rows := s.fetchAurData(ctx, targets)
	dataByName := make(map[string]map[string]any, len(rows))
	for _, r := range rows {
		if name, ok := r["Name"].(string); ok && name != "" {
			dataByName[name] = r
		}
	}
	logging.Infof("sync", "AUR 信息拉取完成：请求 %d 个包，返回 %d 条", len(targets), len(dataByName))
	res := &UpdateAurInfoResult{}
	for i, name := range targets {
		s.upsertProgress(ctx, i+1, len(targets), 0.1, 0.9, name)
		sw, ok := byName[name]
		if !ok {
			continue
		}
		data, ok := dataByName[name]
		if !ok {
			_ = s.Store.MarkAurSyncError(sw.SoftwareID, "未获取到 AUR 信息")
			logging.Warnf("sync", "更新 AUR 信息 %s 失败：未获取到 AUR 信息", name)
			res.Failed++
			continue
		}
		f := store.ParseAurFields(data)
		flagged := f.OutOfDate != nil && *f.OutOfDate
		info := &model.AurInfo{
			SoftwareID:    sw.SoftwareID,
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
		if err := s.Store.UpsertAurInfo(info); err != nil {
			logging.Warnf("sync", "更新 AUR 信息 %s 失败：%v", name, err)
			res.Failed++
			continue
		}
		_ = s.Store.RecomputeOutdatedFromAur(sw.SoftwareID, info.AurVersion, flagged, sw.Pkgname)
		res.Updated++
		logging.Debugf("sync", "更新 AUR 信息 %s 成功：版本 %s", name, optLogStr(info.AurVersion))
	}
	logging.Infof("sync", "AUR 信息更新完成：共 %d 个包，成功 %d，失败 %d", len(targets), res.Updated, res.Failed)
	return res, nil
}

// SearchAurPackages 按关键字搜索 AUR 包。
func (s *SyncService) SearchAurPackages(ctx context.Context, keyword string) ([]map[string]any, error) {
	return aur.SearchPackages(ctx, s.Client, keyword)
}

// ImportAurPackage 查询并导入单个 AUR 包（新建时上游地址留空）。
func (s *SyncService) ImportAurPackage(ctx context.Context, pkgname string) (bool, error) {
	if pkgname == "" {
		return false, apperr.New(apperr.CodeInvalidInput, "包名不能为空")
	}
	data, err := aur.GetPackageInfo(ctx, s.Client, pkgname)
	if err != nil {
		return false, err
	}
	if data == nil {
		return false, apperr.Newf(apperr.CodePackageNotFound, "AUR 未找到包 '%s'", pkgname)
	}
	return s.Store.UpsertOne(pkgname, data)
}

func optLogStr(p *string) string {
	if p == nil || *p == "" {
		return "-"
	}
	return *p
}
