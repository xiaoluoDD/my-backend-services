package main

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/xiaoluoDD/my-backend-services/internal/db"
)

func handleDepartmentProgress(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		listDepartmentProgress(w, r)
	case http.MethodPut:
		putDepartmentProgress(w, r)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"ok": false, "error": "请使用 GET 或 PUT",
		})
	}
}

func listDepartmentProgress(w http.ResponseWriter, r *http.Request) {
	year := r.URL.Query().Get("year")
	status := r.URL.Query().Get("status")
	result, err := db.ListDepartmentProgress(sqlDB, year, status)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"ok": false, "error": err.Error(),
		})
		return
	}
	projects := result.Projects
	if projects == nil {
		projects = []db.ProjectDepartmentProgressRow{}
	}
	years := result.Years
	if years == nil {
		years = []string{}
	}
	columns := result.Columns
	if columns == nil {
		columns = []db.DeptProgressColumn{}
	}
	catalog := result.Catalog
	if catalog == nil {
		catalog = []db.DeptProgressColumn{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":       true,
		"count":    len(projects),
		"catalog":  catalog,
		"columns":  columns,
		"projects": projects,
		"years":    years,
	})
}

func putDepartmentProgress(w http.ResponseWriter, r *http.Request) {
	user, ok := requireManageAccounts(w, r)
	if !ok {
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "请求体格式错误",
		})
		return
	}

	var peek struct {
		Columns *[]string `json:"columns"`
	}
	if err := json.Unmarshal(body, &peek); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "请求体格式错误",
		})
		return
	}

	updatedBy := user.Username
	if display := user.DisplayName; display != "" {
		updatedBy = display
	}

	// 保存自定义表头
	if peek.Columns != nil {
		if err := db.SaveDeptProgressColumnKeys(sqlDB, *peek.Columns); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{
				"ok": false, "error": err.Error(),
			})
			return
		}
		cols := db.BuildDeptProgressColumns(*peek.Columns)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":      true,
			"msg":     "表头已保存",
			"columns": cols,
		})
		return
	}

	var req struct {
		ProjectID int64  `json:"project_id"`
		StageKey  string `json:"stage_key"`
		Progress  *int   `json:"progress"`
		IsNA      *bool  `json:"is_na"`
		Clear     bool   `json:"clear"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "请提供 project_id、stage_key",
		})
		return
	}
	if req.ProjectID <= 0 || req.StageKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "请提供 project_id、stage_key",
		})
		return
	}

	isNA := req.IsNA != nil && *req.IsNA
	if err := db.UpsertStageProgress(sqlDB, req.ProjectID, req.StageKey, req.Progress, isNA, req.Clear, updatedBy); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":  true,
		"msg": "进度已保存",
	})
}
