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
	erpMaxBatchItems = 200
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

type erpProcurementItem struct {
	WorkNo   string `json:"work_no"`
	Progress *int   `json:"progress"`
}

type erpProcurementResult struct {
	OK        bool   `json:"ok"`
	WorkNo    string `json:"work_no,omitempty"`
	Progress  *int   `json:"progress,omitempty"`
	ProjectID int64  `json:"project_id,omitempty"`
	Error     string `json:"error,omitempty"`
}

func applyERPProcurementItem(item erpProcurementItem) erpProcurementResult {
	workNo := strings.TrimSpace(item.WorkNo)
	if workNo == "" {
		return erpProcurementResult{OK: false, Error: "请提供 work_no"}
	}
	if item.Progress == nil {
		return erpProcurementResult{OK: false, WorkNo: workNo, Error: "请提供 progress（0–100）"}
	}
	progress := *item.Progress
	if progress < 0 || progress > 100 {
		return erpProcurementResult{OK: false, WorkNo: workNo, Error: "progress 须为 0–100 的整数"}
	}

	project, err := db.GetProjectByWorkNo(sqlDB, workNo)
	if err != nil {
		if err == sql.ErrNoRows {
			return erpProcurementResult{OK: false, WorkNo: workNo, Error: "未找到工番号"}
		}
		return erpProcurementResult{OK: false, WorkNo: workNo, Error: err.Error()}
	}

	if err := db.UpsertStageProgress(sqlDB, project.ID, db.StageKeyProcurement, &progress, false, false, "ERP"); err != nil {
		return erpProcurementResult{OK: false, WorkNo: workNo, Error: err.Error()}
	}
	return erpProcurementResult{
		OK:        true,
		WorkNo:    project.WorkNo,
		Progress:  &progress,
		ProjectID: project.ID,
	}
}

// POST /api/integrations/erp/procurement-progress
// 单条：{ "work_no": "GW25095", "progress": 80 }
// 批量：{ "items": [ { "work_no": "...", "progress": 80 }, ... ] } 最多 200 条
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
		WorkNo   string               `json:"work_no"`
		Progress *int                 `json:"progress"`
		Items    []erpProcurementItem `json:"items"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "请求体格式错误",
		})
		return
	}

	// 批量
	if req.Items != nil {
		if len(req.Items) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{
				"ok": false, "error": "items 不能为空",
			})
			return
		}
		if len(req.Items) > erpMaxBatchItems {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{
				"ok": false, "error": "items 最多 200 条",
			})
			return
		}
		results := make([]erpProcurementResult, 0, len(req.Items))
		okCount := 0
		for _, item := range req.Items {
			res := applyERPProcurementItem(item)
			if res.OK {
				okCount++
			}
			results = append(results, res)
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":      okCount == len(results),
			"msg":     "批量处理完成",
			"count":   len(results),
			"success": okCount,
			"failed":  len(results) - okCount,
			"results": results,
		})
		return
	}

	// 单条
	res := applyERPProcurementItem(erpProcurementItem{WorkNo: req.WorkNo, Progress: req.Progress})
	if !res.OK {
		status := http.StatusBadRequest
		if res.Error == "未找到工番号" {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]interface{}{
			"ok": false, "error": res.Error, "work_no": res.WorkNo,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":         true,
		"msg":        "采购品进度已更新",
		"project_id": res.ProjectID,
		"work_no":    res.WorkNo,
		"progress":   *res.Progress,
	})
}
