package main

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/xiaoluoDD/my-backend-services/internal/db"
)

const (
	erpAPIKeyEnv     = "ERP_API_KEY"
	erpAPIKeyDefault = "ProjectShow-ERP-2026"
)

func erpAPIKey() string {
	if v := strings.TrimSpace(os.Getenv(erpAPIKeyEnv)); v != "" {
		return v
	}
	return erpAPIKeyDefault
}

func requireERPAPIKey(w http.ResponseWriter, r *http.Request) bool {
	expected := erpAPIKey()
	got := strings.TrimSpace(r.Header.Get("X-Api-Key"))
	if got == "" {
		// 兼容 Authorization: ApiKey xxx / Bearer xxx
		h := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(h), "apikey ") {
			got = strings.TrimSpace(h[7:])
		} else if strings.HasPrefix(h, "Bearer ") {
			got = strings.TrimSpace(h[len("Bearer "):])
		}
	}
	if got == "" || got != expected {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{
			"ok": false, "error": "无效的 API Key",
		})
		return false
	}
	return true
}

// POST /api/integrations/erp/procurement-progress
// Body: { "work_no": "GW25095", "progress": 80 }
func handleERPProcurementProgress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"ok": false, "error": "请使用 POST",
		})
		return
	}
	if !requireERPAPIKey(w, r) {
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "请求体格式错误",
		})
		return
	}
	var req struct {
		WorkNo   string `json:"work_no"`
		Progress *int   `json:"progress"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "请求体格式错误",
		})
		return
	}
	workNo := strings.TrimSpace(req.WorkNo)
	if workNo == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "请提供 work_no",
		})
		return
	}
	if req.Progress == nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "请提供 progress（0–100）",
		})
		return
	}
	progress := *req.Progress
	if progress < 0 || progress > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "progress 须为 0–100 的整数",
		})
		return
	}

	project, err := db.GetProjectByWorkNo(sqlDB, workNo)
	if err != nil {
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusNotFound, map[string]interface{}{
				"ok": false, "error": "未找到工番号",
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"ok": false, "error": err.Error(),
		})
		return
	}

	if err := db.UpsertStageProgress(sqlDB, project.ID, db.StageKeyProcurement, &progress, false, false, "ERP"); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":         true,
		"msg":        "采购品进度已更新",
		"project_id": project.ID,
		"work_no":    project.WorkNo,
		"progress":   progress,
	})
}
