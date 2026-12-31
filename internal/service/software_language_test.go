package service

import (
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// TestUpdateSoftwareKeepsInferredLanguages 校验编辑软件（表单不提交语言）时不会清空
// 依赖推断出的语言标签，显式传入空切片才清空。
func TestUpdateSoftwareKeepsInferredLanguages(t *testing.T) {
	st := newTestStore(t)
	sid, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname: "demo-bin", PackageTypeID: model.PackageBinary, CheckerTypeID: model.CheckerGitHubAPI,
	})
	if err != nil {
		t.Fatal(err)
	}
	dep := `["electron32-bin"]`
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: sid, Depends: &dep}); err != nil {
		t.Fatal(err)
	}
	svc := NewSoftwareService(st)
	before, _ := st.GetSoftwareByName("demo-bin")
	if len(before.LanguageIDs) != 1 {
		t.Fatalf("应推断出 Electron: %+v", before.LanguageIDs)
	}
	outdated := false
	in := SoftwareFormInput{
		SoftwareID: &sid, Pkgname: "demo-bin", PackageTypeID: 2, CheckerTypeID: 2,
		IsOutdated: &outdated, AutoCheckEnabled: true,
	}
	if err := svc.UpdateSoftware(in); err != nil {
		t.Fatal(err)
	}
	after, _ := st.GetSoftwareByName("demo-bin")
	if len(after.LanguageIDs) != 1 || after.LanguageIDs[0] != before.LanguageIDs[0] {
		t.Fatalf("编辑软件不应清空语言: before=%v after=%v", before.LanguageIDs, after.LanguageIDs)
	}
	in.LanguageIDs = []int64{}
	if err := svc.UpdateSoftware(in); err != nil {
		t.Fatal(err)
	}
	after, _ = st.GetSoftwareByName("demo-bin")
	if len(after.LanguageIDs) != 0 {
		t.Fatalf("显式空切片应清空语言: %+v", after.LanguageIDs)
	}
}
