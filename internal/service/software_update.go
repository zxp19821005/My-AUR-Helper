// software_update.go 实现软件更新工作台：状态推导、dry-run 预览与批量写回。
package service

import (
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

// SoftwareUpdateService 封装软件更新工作台业务。
type SoftwareUpdateService struct {
	Store *store.Store
}

// NewSoftwareUpdateService 创建软件更新服务。
func NewSoftwareUpdateService(st *store.Store) *SoftwareUpdateService {
	return &SoftwareUpdateService{Store: st}
}

func deriveStatus(upstreamRaw, targetVersion string, local *LocalPkgbuild) model.SoftwareUpdateStatus {
	if strings.TrimSpace(upstreamRaw) == "" {
		return model.UpdateNoUpstream
	}
	if local == nil || local.Pkgver == "" {
		return model.UpdateMissing
	}
	if strings.TrimSpace(local.Pkgver) == targetVersion {
		return model.UpdateLocalUpdated
	}
	return model.UpdatePending
}

// ListSoftwareUpdates 列出 is_outdated=1 的软件包写回状态（只读）。
func (s *SoftwareUpdateService) ListSoftwareUpdates() ([]model.SoftwareUpdateItem, error) {
	rows, err := s.Store.ListUpdateCandidates()
	if err != nil {
		return nil, err
	}
	aurDir := settingString(s.Store, "aur_packages_dir", "")
	if strings.TrimSpace(aurDir) == "" {
		return nil, apperr.New(apperr.CodeConfigError, "AUR 文件目录未配置，请先在设置中填写 aur_packages_dir")
	}
	items := make([]model.SoftwareUpdateItem, 0, len(rows))
	for _, row := range rows {
		upstreamRaw := ""
		if row.UpstreamVersion != nil {
			upstreamRaw = *row.UpstreamVersion
		}
		target := version.NormalizedUpstream(upstreamRaw)
		local, _ := ReadLocalPkgbuild(aurDir, row.Pkgname)
		item := model.SoftwareUpdateItem{
			SoftwareID: row.SoftwareID, Pkgname: row.Pkgname, AurVersion: row.AurVersion,
			UpstreamVersion: row.UpstreamVersion, TargetVersion: target,
			AurOutOfDate: row.OutOfDate, LastChecked: row.LastChecked,
		}
		if local != nil {
			pv, pr, path := local.Pkgver, local.Pkgrel, local.Path
			item.LocalPkgver = &pv
			item.LocalPkgrel = &pr
			item.PkgbuildPath = &path
		}
		item.Status = deriveStatus(upstreamRaw, target, local)
		items = append(items, item)
	}
	return items, nil
}

// RewritePlan 是单个包的改写计划（尚未写盘）。
type RewritePlan struct {
	Path      string
	Rewritten string
	OldPkgver string
	OldPkgrel string
	NewPkgver string
	Diff      string
}

func (s *SoftwareUpdateService) planRewrite(pkgname string) (*RewritePlan, error) {
	if err := ValidatePkgname(pkgname); err != nil {
		return nil, err
	}
	root := settingString(s.Store, "aur_packages_dir", "")
	upstream, err := s.Store.GetUpstreamVersionFor(pkgname)
	if err != nil {
		return nil, err
	}
	if upstream == nil {
		return nil, apperr.Newf(apperr.CodeVersionCheckError, "%s 无上游版本信息，请先执行上游检查", pkgname)
	}
	newPkgver := version.NormalizedUpstream(*upstream)
	local, err := ReadLocalPkgbuild(root, pkgname)
	if err != nil {
		return nil, err
	}
	if local == nil {
		return nil, apperr.Newf(apperr.CodeFileNotFound, "%s 缺少 PKGBUILD", pkgname)
	}
	rewritten, diff, oldPkgver, oldPkgrel, err := BuildRewrite(local.Content, newPkgver)
	if err != nil {
		return nil, err
	}
	return &RewritePlan{
		Path: local.Path, Rewritten: rewritten, OldPkgver: oldPkgver,
		OldPkgrel: oldPkgrel, NewPkgver: newPkgver, Diff: diff,
	}, nil
}

// PreviewSoftwareUpdates 预览一批软件包的 PKGBUILD 变更（绝不写盘，与入参同序）。
func (s *SoftwareUpdateService) PreviewSoftwareUpdates(pkgnames []string) []model.SoftwareUpdatePreview {
	out := make([]model.SoftwareUpdatePreview, 0, len(pkgnames))
	for _, pkgname := range pkgnames {
		plan, err := s.planRewrite(pkgname)
		if err != nil {
			msg := err.Error()
			out = append(out, model.SoftwareUpdatePreview{Pkgname: pkgname, Error: &msg})
			continue
		}
		out = append(out, model.SoftwareUpdatePreview{
			Pkgname: pkgname, PkgbuildPath: plan.Path,
			OldPkgver: plan.OldPkgver, NewPkgver: plan.NewPkgver,
			OldPkgrel: plan.OldPkgrel, NewPkgrel: "1", Diff: plan.Diff,
		})
	}
	return out
}

// ApplySoftwareUpdates 重新生成计划并备份写回，逐包返回结果（单包失败不中断）。
func (s *SoftwareUpdateService) ApplySoftwareUpdates(pkgnames []string) []model.SoftwareUpdateApplyResult {
	out := make([]model.SoftwareUpdateApplyResult, 0, len(pkgnames))
	for _, pkgname := range pkgnames {
		plan, err := s.planRewrite(pkgname)
		if err != nil {
			out = append(out, model.SoftwareUpdateApplyResult{
				Pkgname: pkgname, Success: false, Message: err.Error(),
			})
			continue
		}
		backup, err := BackupAndWrite(plan.Path, plan.Rewritten)
		if err != nil {
			out = append(out, model.SoftwareUpdateApplyResult{
				Pkgname: pkgname, Success: false, Message: err.Error(),
			})
			continue
		}
		msg := plan.OldPkgver + " → " + plan.NewPkgver + "（pkgrel " + plan.OldPkgrel + " → 1）"
		out = append(out, model.SoftwareUpdateApplyResult{
			Pkgname: pkgname, Success: true, Message: msg, BackupPath: &backup,
		})
	}
	return out
}
