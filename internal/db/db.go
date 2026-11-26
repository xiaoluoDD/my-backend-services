package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// DefaultPath 默认数据库文件路径（相对进程工作目录）。
const DefaultPath = "data/wecom.db"

// Open 打开 SQLite 并执行迁移。
func Open(path string) (*sql.DB, error) {
	if path == "" {
		path = os.Getenv("DB_PATH")
	}
	if path == "" {
		path = DefaultPath
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}
	filePath = absPath

	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)"
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetConnMaxLifetime(time.Hour)

	if err := migrate(sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return sqlDB, nil
}

func migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS app_users (
			userid TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			mobile TEXT NOT NULL DEFAULT '',
			departments TEXT NOT NULL DEFAULT '',
			sources TEXT NOT NULL DEFAULT '',
			active INTEGER NOT NULL DEFAULT 1,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS sync_runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			started_at TEXT NOT NULL,
			finished_at TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			user_count INTEGER NOT NULL DEFAULT 0,
			error_message TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS corp_info (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_app_users_active ON app_users(active)`,
		`CREATE TABLE IF NOT EXISTS projects (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			year TEXT NOT NULL DEFAULT '',
			work_no TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL DEFAULT '',
			manager_userid TEXT NOT NULL DEFAULT '',
			manager_name TEXT NOT NULL DEFAULT '',
			group_chat TEXT NOT NULL DEFAULT '',
			group_chat_id TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			start_date TEXT NOT NULL DEFAULT '',
			end_date TEXT NOT NULL DEFAULT '',
			tasks TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_projects_year ON projects(year)`,
		`CREATE TABLE IF NOT EXISTS project_members (
			project_id INTEGER NOT NULL,
			userid TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (project_id, userid),
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_members_userid ON project_members(userid)`,
		`CREATE TABLE IF NOT EXISTS departments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE COLLATE NOCASE,
			updated_at TEXT NOT NULL
		)`,
		// app_user_departments：成员与部门的多对多关系（一人可属于多个企业微信部门）。
		`CREATE TABLE IF NOT EXISTS app_user_departments (
			userid TEXT NOT NULL,
			department_id INTEGER NOT NULL,
			PRIMARY KEY (userid, department_id),
			FOREIGN KEY (department_id) REFERENCES departments(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_app_user_departments_dept ON app_user_departments(department_id)`,
		`CREATE TABLE IF NOT EXISTS project_subtasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			content TEXT NOT NULL DEFAULT '',
			owner_userid TEXT NOT NULL DEFAULT '',
			owner_name TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			planned_start_date TEXT NOT NULL DEFAULT '',
			actual_start_date TEXT NOT NULL DEFAULT '',
			planned_end_date TEXT NOT NULL DEFAULT '',
			actual_end_date TEXT NOT NULL DEFAULT '',
			remark TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_subtasks_project ON project_subtasks(project_id)`,
		`CREATE TABLE IF NOT EXISTS project_subtask_members (
			subtask_id INTEGER NOT NULL,
			userid TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (subtask_id, userid),
			FOREIGN KEY (subtask_id) REFERENCES project_subtasks(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_subtask_members_subtask ON project_subtask_members(subtask_id)`,
		`CREATE TABLE IF NOT EXISTS app_settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS reminder_sent (
			project_id INTEGER NOT NULL,
			kind TEXT NOT NULL,
			sent_date TEXT NOT NULL,
			sent_at TEXT NOT NULL,
			PRIMARY KEY (project_id, kind, sent_date)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_reminder_sent_date ON reminder_sent(sent_date)`,
		`CREATE TABLE IF NOT EXISTS subtask_reminder_sent (
			subtask_id INTEGER NOT NULL,
			kind TEXT NOT NULL,
			sent_date TEXT NOT NULL,
			sent_at TEXT NOT NULL,
			PRIMARY KEY (subtask_id, kind, sent_date)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_subtask_reminder_sent_date ON subtask_reminder_sent(sent_date)`,
		`CREATE TABLE IF NOT EXISTS user_reminder_sent (
			userid TEXT NOT NULL,
			kind TEXT NOT NULL,
			sent_date TEXT NOT NULL,
			sent_at TEXT NOT NULL,
			PRIMARY KEY (userid, kind, sent_date)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_user_reminder_sent_date ON user_reminder_sent(sent_date)`,
		`CREATE TABLE IF NOT EXISTS accounts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE COLLATE NOCASE,
			display_name TEXT NOT NULL DEFAULT '',
			role TEXT NOT NULL DEFAULT 'user',
			password_hash TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS auth_sessions (
			token TEXT PRIMARY KEY,
			username TEXT NOT NULL,
			role TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_sessions_username ON auth_sessions(username)`,
		`CREATE TABLE IF NOT EXISTS account_login_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL COLLATE NOCASE,
			logged_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_account_login_logs_user_time
			ON account_login_logs(username, logged_at DESC)`,
		`CREATE TABLE IF NOT EXISTS project_department_progress (
			project_id INTEGER NOT NULL,
			department_id INTEGER NOT NULL,
			progress INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL,
			updated_by TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (project_id, department_id),
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
			FOREIGN KEY (department_id) REFERENCES departments(id) ON DELETE CASCADE
		)`,
		// 自定义阶段进度（表头可选部门/工序；采购品进度为固定首列）
		`CREATE TABLE IF NOT EXISTS project_stage_progress (
			project_id INTEGER NOT NULL,
			stage_key TEXT NOT NULL,
			progress INTEGER NOT NULL DEFAULT 0,
			is_na INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL,
			updated_by TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (project_id, stage_key),
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	if err := ensureColumn(db, "app_users", "department_id", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := ensureColumn(db, "project_members", "source", "TEXT NOT NULL DEFAULT 'explicit'"); err != nil {
		return err
	}
	// wecom_dept_id：部门是否来自企业微信通讯录同步（>0 表示已与企业微信部门关联，
	// 名称由企业微信通讯录决定；=0 表示纯手动创建的部门）。
	if err := ensureColumn(db, "departments", "wecom_dept_id", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if _, err := db.Exec(
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_departments_wecom_id
		 ON departments(wecom_dept_id) WHERE wecom_dept_id > 0`,
	); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	// 历史数据迁移：把旧的单部门字段 app_users.department_id 回填进多对多关系表，
	// 之后该字段仅作为「主部门」兼容展示用，真正的归属以 app_user_departments 为准。
	if _, err := db.Exec(
		`INSERT OR IGNORE INTO app_user_departments (userid, department_id)
		 SELECT userid, department_id FROM app_users WHERE department_id > 0`,
	); err != nil {
		return fmt.Errorf("migrate: backfill app_user_departments: %w", err)
	}
	if err := createWarehouseTables(db); err != nil {
		return err
	}
	return seedProjectsIfEmpty(db)
}

func ensureColumn(db *sql.DB, table, column, def string) error {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, def))
	if err != nil {
		return fmt.Errorf("add column %s.%s: %w", table, column, err)
	}
	return nil
}

