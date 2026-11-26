package db

import (
	"path/filepath"
	"testing"
)

func TestGetProjectByWorkNoAndProcurementUpsert(t *testing.T) {
	dir := t.TempDir()
	sqlDB, err := Open(filepath.Join(dir, "erp-procurement.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	id, err := CreateProject(sqlDB, Project{
		Year:   "2026",
		WorkNo: "GW25095",
		Name:   "ERP联调",
	})
	if err != nil {
		t.Fatal(err)
	}

	p, err := GetProjectByWorkNo(sqlDB, "  GW25095  ")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != id || p.WorkNo != "GW25095" {
		t.Fatalf("got %+v, want id=%d GW25095", p, id)
	}

	if _, err := GetProjectByWorkNo(sqlDB, "NO-SUCH"); err == nil {
		t.Fatal("expected missing work_no error")
	}

	prog := 80
	if err := UpsertStageProgress(sqlDB, id, StageKeyProcurement, &prog, false, false, "ERP"); err != nil {
		t.Fatal(err)
	}
	result, err := ListDepartmentProgress(sqlDB, "2026", "")
	if err != nil {
		t.Fatal(err)
	}
	var found *ProjectDepartmentProgressRow
	for i := range result.Projects {
		if result.Projects[i].ProjectID == id {
			found = &result.Projects[i]
			break
		}
	}
	if found == nil {
		t.Fatal("project missing in dept progress")
	}
	cell := found.Cells[StageKeyProcurement]
	if cell.IsNA || cell.Progress == nil || *cell.Progress != 80 {
		t.Fatalf("采购品进度=%+v, want 80", cell)
	}
}
