// fileops_dedup.go 实现备份去重计划（保留最新版本，同一物理文件只删记录不删文件）。
package service

import (
	"errors"
	"fmt"
	"os"

	"github.com/zxp19821005/My-AUR-Helper/internal/store"
	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

// BackupPkgEntry 是去重用的备份条目。
type BackupPkgEntry struct {
	ID       int64
	Filename string
	Version  string
	FullPath string
}

// PkgBackupMap 按包名分组的备份条目映射。
type PkgBackupMap map[string][]BackupPkgEntry

// DedupPlan 是去重执行计划：files 需删文件+记录，duplicateRecords 只删记录。
type DedupPlan struct {
	Files            []BackupPkgEntry
	DuplicateRecords []BackupPkgEntry
}

// DeduplicateResult 是去重结果。
type DeduplicateResult struct {
	RemovedFiles   int      `json:"removed_files"`
	RemovedRecords int      `json:"removed_records"`
	Errors         []string `json:"errors"`
}

// collectPkgMap 从数据库读取全部备份记录并按包名分组。
func collectPkgMap(st *store.Store) (PkgBackupMap, error) {
	entries, err := st.GetAllBackupSoftware()
	if err != nil {
		return nil, err
	}
	out := PkgBackupMap{}
	for _, e := range entries {
		name, epoch, pkgver, pkgrel, _, ok := ParsePkgFilename(e.Filename)
		if !ok {
			continue
		}
		fullVer := fmt.Sprintf("%s-%s", pkgver, pkgrel)
		if epoch > 0 {
			fullVer = fmt.Sprintf("%d:%s-%s", epoch, pkgver, pkgrel)
		}
		out[name] = append(out[name], BackupPkgEntry{
			ID: e.ID, Filename: e.Filename, Version: fullVer, FullPath: e.FullPath,
		})
	}
	return out, nil
}

// PlanDedup 生成去重计划：每个包保留版本最大项（相同取首项），其余按路径去重。
func PlanDedup(pkgMap PkgBackupMap) DedupPlan {
	var plan DedupPlan
	bestIdx := make(map[string]int, len(pkgMap))
	protected := make(map[string]bool)
	for name, entries := range pkgMap {
		best := 0
		for i := 1; i < len(entries); i++ {
			if version.CompareVercmp(entries[i].Version, entries[best].Version) == version.GreaterThan {
				best = i
			}
		}
		bestIdx[name] = best
		protected[entries[best].FullPath] = true
	}
	scheduled := make(map[string]bool)
	for name, entries := range pkgMap {
		if len(entries) <= 1 {
			continue
		}
		best := bestIdx[name]
		for i, e := range entries {
			if i == best {
				continue
			}
			if protected[e.FullPath] || scheduled[e.FullPath] {
				plan.DuplicateRecords = append(plan.DuplicateRecords, e)
				continue
			}
			scheduled[e.FullPath] = true
			plan.Files = append(plan.Files, e)
		}
	}
	return plan
}

// DeduplicateBackups 执行备份去重：删旧版本文件与记录，重复记录仅删记录。
// progress 可为 nil，回调参数为 (current, total, filename, message)。
func DeduplicateBackups(st *store.Store, progress func(current, total int, filename, message string)) (*DeduplicateResult, error) {
	pkgMap, err := collectPkgMap(st)
	if err != nil {
		return nil, err
	}
	plan := PlanDedup(pkgMap)
	result := &DeduplicateResult{Errors: []string{}}
	total := len(plan.Files)
	recordIDs := make([]int64, 0, len(plan.DuplicateRecords)+len(plan.Files))
	for _, e := range plan.DuplicateRecords {
		recordIDs = append(recordIDs, e.ID)
	}
	for i, e := range plan.Files {
		err := os.Remove(e.FullPath)
		switch {
		case err == nil:
			result.RemovedFiles++
			recordIDs = append(recordIDs, e.ID)
			if progress != nil {
				progress(i+1, total, e.Filename, fmt.Sprintf("[%d/%d] 删除: %s", i+1, total, e.Filename))
			}
		case errors.Is(err, os.ErrNotExist):
			recordIDs = append(recordIDs, e.ID)
			if progress != nil {
				progress(i+1, total, e.Filename, fmt.Sprintf("[%d/%d] 清理悬空记录: %s", i+1, total, e.Filename))
			}
		default:
			result.Errors = append(result.Errors, fmt.Sprintf("删除文件失败 %s: %v", e.FullPath, err))
			if progress != nil {
				progress(i+1, total, e.Filename, fmt.Sprintf("[%d/%d] 失败: %s (%v)", i+1, total, e.Filename, err))
			}
		}
	}
	for _, id := range recordIDs {
		if err := st.DeleteBackupSoftware(id); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("删除数据库记录失败 id=%d: %v", id, err))
			continue
		}
		result.RemovedRecords++
	}
	return result, nil
}
