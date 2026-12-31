package store

import (
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

func TestInferredLanguagesOnAurUpsert(t *testing.T) {
	st := newP3Store(t)
	sid, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname: "app-bin", PackageTypeID: model.PackageBinary, CheckerTypeID: model.CheckerGitHubAPI,
	})
	if err != nil {
		t.Fatal(err)
	}
	dep := `["electron32-bin","gtk3"]`
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: sid, Depends: &dep}); err != nil {
		t.Fatal(err)
	}
	sw, err := st.GetSoftwareByName("app-bin")
	if err != nil || sw == nil {
		t.Fatal(err)
	}
	if len(sw.LanguageIDs) != 1 {
		t.Fatalf("electron 依赖应推断出 1 个语言: %+v", sw.LanguageIDs)
	}
	langs, _ := st.GetAllLanguages()
	byID := map[int64]string{}
	for _, l := range langs {
		byID[l.ID] = l.Name
	}
	if byID[sw.LanguageIDs[0]] != "Electron" {
		t.Fatalf("应推断为 Electron，实际 %q", byID[sw.LanguageIDs[0]])
	}
	// 依赖更新后应覆盖旧语言（rust 编译包）。
	dep2 := `["glibc"]`
	mk := `["rustup"]`
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: sid, Depends: &dep2, MakeDepends: &mk}); err != nil {
		t.Fatal(err)
	}
	sw, _ = st.GetSoftwareByName("app-bin")
	if len(sw.LanguageIDs) != 1 || byID[sw.LanguageIDs[0]] != "Rust" {
		t.Fatalf("依赖变更后应覆盖为 Rust: %+v", sw.LanguageIDs)
	}
	// 无依赖时清空语言。
	empty := `[]`
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: sid, Depends: &empty}); err != nil {
		t.Fatal(err)
	}
	sw, _ = st.GetSoftwareByName("app-bin")
	if len(sw.LanguageIDs) != 0 {
		t.Fatalf("无依赖时应清空语言: %+v", sw.LanguageIDs)
	}
}

func TestRecomputeAllLanguagesReplacesGitHubLanguages(t *testing.T) {
	st := newP3Store(t)
	// 模拟旧版 GitHub languages 写入的语言标签。
	goID, err := st.GetOrCreateLanguageID("Go")
	if err != nil {
		t.Fatal(err)
	}
	sid, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname: "node-app", PackageTypeID: model.PackageCompiled, CheckerTypeID: model.CheckerGitHubTags,
		LanguageIDs: []int64{goID},
	})
	if err != nil {
		t.Fatal(err)
	}
	dep := `["nodejs","npm"]`
	mk := `["gcc","cmake"]`
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: sid, Depends: &dep, MakeDepends: &mk}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecomputeAllLanguages(); err != nil {
		t.Fatal(err)
	}
	sw, _ := st.GetSoftwareByName("node-app")
	langs, _ := st.GetAllLanguages()
	byID := map[int64]string{}
	for _, l := range langs {
		byID[l.ID] = l.Name
	}
	if len(sw.LanguageIDs) != 1 || byID[sw.LanguageIDs[0]] != "TypeScript" {
		t.Fatalf("重算后应为 TypeScript（不再保留 Go）: %+v", sw.LanguageIDs)
	}
}

func TestCustomLanguageRuleRecompute(t *testing.T) {
	st := newP3Store(t)
	sid, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname: "custom-app", PackageTypeID: model.PackageCompiled, CheckerTypeID: model.CheckerGitHubTags,
	})
	if err != nil {
		t.Fatal(err)
	}
	dep := `["mytool-bin"]`
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: sid, Depends: &dep}); err != nil {
		t.Fatal(err)
	}
	// 默认规则不应识别 mytool。
	sw, _ := st.GetSoftwareByName("custom-app")
	if len(sw.LanguageIDs) != 0 {
		t.Fatalf("默认规则不应命中 mytool: %+v", sw.LanguageIDs)
	}
	// 用户自定义语言规则后重算应生效。
	if _, err := st.UpsertLanguage(&model.EnumProgrammingLanguage{Name: "MyLang", DependsKeywords: "mytool*"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecomputeAllLanguages(); err != nil {
		t.Fatal(err)
	}
	sw, _ = st.GetSoftwareByName("custom-app")
	langs, _ := st.GetAllLanguages()
	byID := map[int64]string{}
	for _, l := range langs {
		byID[l.ID] = l.Name
	}
	if len(sw.LanguageIDs) != 1 || byID[sw.LanguageIDs[0]] != "MyLang" {
		t.Fatalf("自定义规则应推断为 MyLang: %+v", sw.LanguageIDs)
	}
	// 规则修改后应重新计算。
	if _, err := st.UpsertLanguage(&model.EnumProgrammingLanguage{Name: "MyLang", DependsKeywords: "other*"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecomputeAllLanguages(); err != nil {
		t.Fatal(err)
	}
	sw, _ = st.GetSoftwareByName("custom-app")
	if len(sw.LanguageIDs) != 0 {
		t.Fatalf("规则修改后应清空: %+v", sw.LanguageIDs)
	}
}
