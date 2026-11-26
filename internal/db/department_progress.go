package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	SettingDeptProgressColumns = "dept_progress_columns"
	StageKeyProcurement        = "采购品进度"
)

// DeptProgressStageCatalog 可自定义添加的阶段（表头候选，不含固定首列「采购品进度」）。
var DeptProgressStageCatalog = []string{
	"3D设计",
	"3D评审",
	"3D改修",
	"长周期采购品下单（含电气）",
	"2D下图",
	"外购品下单",
	"电气设计",
	"电气外购件下单",
	"加工制造",
	"检测",
	"油漆",
	"装配",
	"电气装配",
	"精度检测",
	"预集成",
	"电气调试",
	"机器人调试",
	"点检",
	"拆线打包",
	"运输",
}

// DeptProgressColumn 表头一列。
type DeptProgressColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Fixed bool   `json:"fixed,omitempty"`
}

// DeptProgressCell 某项目某阶段单元格。
// Progress 为 nil 且 IsNA=false 表示尚未填写；IsNA=true 表示横杠（不适用）。
type DeptProgressCell struct {
	StageKey  string `json:"stage_key"`
	Progress  *int   `json:"progress"`
	IsNA      bool   `json:"is_na"`
	UpdatedAt string `json:"updated_at,omitempty"`
	UpdatedBy string `json:"updated_by,omitempty"`
}

// ProjectDepartmentProgressRow 部门进度表一行（一个项目）。
type ProjectDepartmentProgressRow struct {
	ProjectID int64                       `json:"project_id"`
	Year      string                      `json:"year"`
	WorkNo    string                      `json:"work_no"`
	Name      string                      `json:"name"`
	Status    string                      `json:"status"`
	Cells     map[string]DeptProgressCell `json:"cells"`
}

type storedStageProgress struct {
	Progress  int
	IsNA      bool
	UpdatedAt string
	UpdatedBy string
}

// DepartmentProgressResult 部门进度列表及表头配置。
type DepartmentProgressResult struct {
	Catalog  []DeptProgressColumn          `json:"catalog"`
	Columns  []DeptProgressColumn          `json:"columns"`
	Projects []ProjectDepartmentProgressRow `json:"projects"`
	Years    []string                      `json:"years"`
}

// ListDepartmentProgress 按年度/完成状态返回项目及自定义阶段进度。
func ListDepartmentProgress(sqlDB *sql.DB, year, status string) (*DepartmentProgressResult, error) {
	projects, err := ListProjects(sqlDB)
	if err != nil {
		return nil, err
	}
	years := collectProjectYears(projects)
	projects = filterProjectsByYear(projects, year)

	selected, err := LoadDeptProgressColumnKeys(sqlDB)
	if err != nil {
		return nil, err
	}
	columns := BuildDeptProgressColumns(selected)

	stored, err := loadAllStageProgress(sqlDB)
	if err != nil {
		return nil, err
	}

	status = strings.TrimSpace(status)
	out := make([]ProjectDepartmentProgressRow, 0, len(projects))
	for _, p := range projects {
		SyncProjectStatus(&p)
		if status != "" && p.Status != status {
			continue
		}
		cells := make(map[string]DeptProgressCell, len(columns))
		for _, col := range columns {
			cell := DeptProgressCell{StageKey: col.Key}
			if s, ok := stored[stageProgressKey{ProjectID: p.ID, StageKey: col.Key}]; ok {
				cell.IsNA = s.IsNA
				cell.UpdatedAt = s.UpdatedAt
				cell.UpdatedBy = s.UpdatedBy
				if !s.IsNA {
					prog := s.Progress
					cell.Progress = &prog
				}
			}
			cells[col.Key] = cell
		}
		out = append(out, ProjectDepartmentProgressRow{
			ProjectID: p.ID,
			Year:      p.Year,
			WorkNo:    p.WorkNo,
			Name:      p.Name,
			Status:    p.Status,
			Cells:     cells,
		})
	}

	return &DepartmentProgressResult{
		Catalog:  catalogColumns(),
		Columns:  columns,
		Projects: out,
		Years:    years,
	}, nil
}

func catalogColumns() []DeptProgressColumn {
	out := make([]DeptProgressColumn, 0, len(DeptProgressStageCatalog))
	for _, name := range DeptProgressStageCatalog {
		out = append(out, DeptProgressColumn{Key: name, Label: name})
	}
	return out
}

// BuildDeptProgressColumns 固定首列「采购品进度」+ 已选自定义阶段（按候选目录顺序）。
func BuildDeptProgressColumns(selected []string) []DeptProgressColumn {
	cols := []DeptProgressColumn{{
		Key:   StageKeyProcurement,
		Label: StageKeyProcurement,
		Fixed: true,
	}}
	want := make(map[string]bool, len(selected))
	for _, k := range selected {
		k = strings.TrimSpace(k)
		if k == "" || k == StageKeyProcurement {
			continue
		}
		want[k] = true
	}
	for _, name := range DeptProgressStageCatalog {
		if want[name] {
			cols = append(cols, DeptProgressColumn{Key: name, Label: name})
		}
	}
	return cols
}

// LoadDeptProgressColumnKeys 读取已配置的自定义表头键（不含采购品进度）。
func LoadDeptProgressColumnKeys(sqlDB *sql.DB) ([]string, error) {
	m, err := listAppSettingsMap(sqlDB)
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(m[SettingDeptProgressColumns])
	if raw == "" {
		return nil, nil
	}
	var keys []string
	if err := json.Unmarshal([]byte(raw), &keys); err != nil {
		return nil, fmt.Errorf("表头配置损坏: %w", err)
	}
	return normalizeSelectedKeys(keys), nil
}

// SaveDeptProgressColumnKeys 保存自定义表头（仅候选目录内的键，按目录顺序）。
func SaveDeptProgressColumnKeys(sqlDB *sql.DB, keys []string) error {
	normalized := normalizeSelectedKeys(keys)
	raw, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	now := time.Now().Format(time.RFC3339)
	tx, err := sqlDB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := upsertAppSetting(tx, SettingDeptProgressColumns, string(raw), now); err != nil {
		return err
	}
	return tx.Commit()
}

func normalizeSelectedKeys(keys []string) []string {
	want := make(map[string]bool, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" || k == StageKeyProcurement {
			continue
		}
		want[k] = true
	}
	out := make([]string, 0, len(DeptProgressStageCatalog))
	for _, name := range DeptProgressStageCatalog {
		if want[name] {
			out = append(out, name)
		}
	}
	return out
}

func IsValidDeptProgressStage(stageKey string) bool {
	stageKey = strings.TrimSpace(stageKey)
	if stageKey == StageKeyProcurement {
		return true
	}
	for _, name := range DeptProgressStageCatalog {
		if name == stageKey {
			return true
		}
	}
	return false
}

type stageProgressKey struct {
	ProjectID int64
	StageKey  string
}

func loadAllStageProgress(sqlDB *sql.DB) (map[stageProgressKey]storedStageProgress, error) {
	rows, err := sqlDB.Query(
		`SELECT project_id, stage_key, progress, is_na, updated_at, updated_by
		 FROM project_stage_progress`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[stageProgressKey]storedStageProgress)
	for rows.Next() {
		var key stageProgressKey
		var s storedStageProgress
		var isNA int
		if err := rows.Scan(&key.ProjectID, &key.StageKey, &s.Progress, &isNA, &s.UpdatedAt, &s.UpdatedBy); err != nil {
			return nil, err
		}
		s.IsNA = isNA != 0
		out[key] = s
	}
	return out, rows.Err()
}

// UpsertStageProgress 写入阶段进度：isNA=true 为横杠；否则 progress 须为 0–100。
// clear=true 时删除该单元格（恢复未填写）。
func UpsertStageProgress(sqlDB *sql.DB, projectID int64, stageKey string, progress *int, isNA, clear bool, updatedBy string) error {
	if projectID <= 0 {
		return fmt.Errorf("无效的项目")
	}
	stageKey = strings.TrimSpace(stageKey)
	if !IsValidDeptProgressStage(stageKey) {
		return fmt.Errorf("无效的阶段列")
	}
	if _, err := GetProject(sqlDB, projectID); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("项目不存在")
		}
		return err
	}

	if clear {
		_, err := sqlDB.Exec(
			`DELETE FROM project_stage_progress WHERE project_id=? AND stage_key=?`,
			projectID, stageKey,
		)
		return err
	}

	now := time.Now().Format(time.RFC3339)
	updatedBy = strings.TrimSpace(updatedBy)
	if isNA {
		_, err := sqlDB.Exec(
			`INSERT INTO project_stage_progress (project_id, stage_key, progress, is_na, updated_at, updated_by)
			 VALUES (?, ?, 0, 1, ?, ?)
			 ON CONFLICT(project_id, stage_key) DO UPDATE SET
			   progress=0,
			   is_na=1,
			   updated_at=excluded.updated_at,
			   updated_by=excluded.updated_by`,
			projectID, stageKey, now, updatedBy,
		)
		return err
	}
	if progress == nil {
		return fmt.Errorf("请提供 progress（0–100）或 is_na")
	}
	if *progress < 0 || *progress > 100 {
		return fmt.Errorf("进度须为 0–100 的整数")
	}
	_, err := sqlDB.Exec(
		`INSERT INTO project_stage_progress (project_id, stage_key, progress, is_na, updated_at, updated_by)
		 VALUES (?, ?, ?, 0, ?, ?)
		 ON CONFLICT(project_id, stage_key) DO UPDATE SET
		   progress=excluded.progress,
		   is_na=0,
		   updated_at=excluded.updated_at,
		   updated_by=excluded.updated_by`,
		projectID, stageKey, *progress, now, updatedBy,
	)
	return err
}
