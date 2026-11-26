package db

import (
	"path/filepath"
	"testing"
)

func TestDeptProgressCustomStages(t *testing.T) {
	dir := t.TempDir()
	sqlDB, err := Open(filepath.Join(dir, "dept-progress.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	projectID, err := CreateProject(sqlDB, Project{
		Year:   "2026",
		WorkNo: "DP-1",
		Name:   "部门进度测试",
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := SaveDeptProgressColumnKeys(sqlDB, []string{"3D设计", "油漆", "不存在的列", "采购品进度"}); err != nil {
		t.Fatal(err)
	}
	keys, err := LoadDeptProgressColumnKeys(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0] != "3D设计" || keys[1] != "油漆" {
		t.Fatalf("keys=%v, want [3D设计 油漆]", keys)
	}

	prog := 40
	if err := UpsertStageProgress(sqlDB, projectID, StageKeyProcurement, &prog, false, false, "admin"); err != nil {
		t.Fatal(err)
	}
	if err := UpsertStageProgress(sqlDB, projectID, "3D设计", nil, true, false, "admin"); err != nil {
		t.Fatal(err)
	}

	result, err := ListDepartmentProgress(sqlDB, "2026", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Columns) != 3 {
		t.Fatalf("columns=%+v, want 3 (采购品+2)", result.Columns)
	}
	if !result.Columns[0].Fixed || result.Columns[0].Key != StageKeyProcurement {
		t.Fatalf("first column=%+v", result.Columns[0])
	}

	var row *ProjectDepartmentProgressRow
	for i := range result.Projects {
		if result.Projects[i].ProjectID == projectID {
			row = &result.Projects[i]
			break
		}
	}
	if row == nil {
		t.Fatal("missing project")
	}
	if row.Status == "" {
		t.Fatal("status empty")
	}
	proc := row.Cells[StageKeyProcurement]
	if proc.IsNA || proc.Progress == nil || *proc.Progress != 40 {
		t.Fatalf("采购品进度=%+v", proc)
	}
	design := row.Cells["3D设计"]
	if !design.IsNA || design.Progress != nil {
		t.Fatalf("3D设计=%+v, want is_na", design)
	}
	paint := row.Cells["油漆"]
	if paint.IsNA || paint.Progress != nil {
		t.Fatalf("油漆未填=%+v", paint)
	}

	if err := UpsertStageProgress(sqlDB, projectID, "3D设计", nil, false, true, "admin"); err != nil {
		t.Fatal(err)
	}
	result, err = ListDepartmentProgress(sqlDB, "2026", row.Status)
	if err != nil {
		t.Fatal(err)
	}
	row = nil
	for i := range result.Projects {
		if result.Projects[i].ProjectID == projectID {
			row = &result.Projects[i]
			break
		}
	}
	if row == nil {
		t.Fatalf("status filter missing project; count=%d", len(result.Projects))
	}
	design = row.Cells["3D设计"]
	if design.IsNA || design.Progress != nil {
		t.Fatalf("cleared cell=%+v", design)
	}

	empty, err := ListDepartmentProgress(sqlDB, "2026", "已完结")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range empty.Projects {
		if p.ProjectID == projectID {
			t.Fatalf("未完结项目不应出现在已完结筛选中: %+v", p)
		}
	}
}
