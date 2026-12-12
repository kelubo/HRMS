package store

import (
	"database/sql"
	"fmt"
	"strings"
)

// Employee 员工档案。ldap_sync_status: pending/synced/failed/disabled。
type Employee struct {
	ID               int64   `json:"id"`
	EmployeeNo       string  `json:"employee_no"`
	Name             string  `json:"name"`
	Company          string  `json:"company"`
	Department       string  `json:"department"`
	Position         string  `json:"position"`
	Email            string  `json:"email"`
	Mobile           string  `json:"mobile"`
	EmploymentStatus string  `json:"employment_status"`
	HireDate         *string `json:"hire_date"`
	SeparationDate   *string `json:"separation_date"`
	Remark           string  `json:"remark"`
	LDAPSyncedAt     *string `json:"ldap_synced_at"`
	LDAPSyncStatus   string  `json:"ldap_sync_status"`
	CreatedAt        string  `json:"created_at"`
	UpdatedAt        string  `json:"updated_at"`
}

// SyncLog LDAP 同步审计记录。
type SyncLog struct {
	ID         int64  `json:"id"`
	EmployeeNo string `json:"employee_no"`
	Action     string `json:"action"`
	Result     string `json:"result"`
	Message    string `json:"message"`
	CreatedAt  string `json:"created_at"`
}

// EmployeeFilter 列表查询条件。
type EmployeeFilter struct {
	Q          string
	Status     string
	Company    string
	Department string
	Limit      int
	Offset     int
}

const employeeColumns = `id, employee_no, name, company, department, position, email, mobile,
 employment_status, hire_date, separation_date, remark, ldap_synced_at, ldap_sync_status, created_at, updated_at`

func scanEmployee(rows *sql.Rows) (*Employee, error) {
	var e Employee
	var company, department, position, email, mobile, remark sql.NullString
	var hire, separation, synced sql.NullString
	if err := rows.Scan(&e.ID, &e.EmployeeNo, &e.Name, &company, &department, &position,
		&email, &mobile, &e.EmploymentStatus, &hire, &separation, &remark,
		&synced, &e.LDAPSyncStatus, &e.CreatedAt, &e.UpdatedAt); err != nil {
		return nil, err
	}
	e.Company, e.Department, e.Position = company.String, department.String, position.String
	e.Email, e.Mobile, e.Remark = email.String, mobile.String, remark.String
	if hire.Valid {
		e.HireDate = &hire.String
	}
	if separation.Valid {
		e.SeparationDate = &separation.String
	}
	if synced.Valid {
		e.LDAPSyncedAt = &synced.String
	}
	return &e, nil
}

func buildEmployeeWhere(f EmployeeFilter) (string, []any) {
	clauses := []string{"1=1"}
	args := []any{}
	if q := strings.TrimSpace(f.Q); q != "" {
		clauses = append(clauses, `(employee_no LIKE ? OR name LIKE ? OR company LIKE ? OR department LIKE ? OR position LIKE ? OR email LIKE ? OR mobile LIKE ?)`)
		for i := 0; i < 7; i++ {
			args = append(args, "%"+q+"%")
		}
	}
	if f.Status != "" {
		clauses = append(clauses, "employment_status = ?")
		args = append(args, f.Status)
	}
	if f.Company != "" {
		clauses = append(clauses, "company = ?")
		args = append(args, f.Company)
	}
	if f.Department != "" {
		clauses = append(clauses, "department = ?")
		args = append(args, f.Department)
	}
	return strings.Join(clauses, " AND "), args
}

// ListEmployees 分页查询员工档案。
func (s *Store) ListEmployees(f EmployeeFilter) ([]Employee, error) {
	where, args := buildEmployeeWhere(f)
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := fmt.Sprintf("SELECT %s FROM employees WHERE %s ORDER BY id DESC LIMIT ? OFFSET ?", employeeColumns, where)
	args = append(args, limit, f.Offset)
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Employee{}
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

// CountEmployees 统计符合条件的记录数。
func (s *Store) CountEmployees(f EmployeeFilter) (int, error) {
	where, args := buildEmployeeWhere(f)
	var n int
	err := s.DB.QueryRow("SELECT COUNT(*) FROM employees WHERE "+where, args...).Scan(&n)
	return n, err
}

// GetEmployee 按内部 ID 查询。
func (s *Store) GetEmployee(id int64) (*Employee, error) {
	row := s.DB.QueryRow("SELECT "+employeeColumns+" FROM employees WHERE id = ?", id)
	var e Employee
	var company, department, position, email, mobile, remark sql.NullString
	var hire, separation, synced sql.NullString
	if err := row.Scan(&e.ID, &e.EmployeeNo, &e.Name, &company, &department, &position,
		&email, &mobile, &e.EmploymentStatus, &hire, &separation, &remark,
		&synced, &e.LDAPSyncStatus, &e.CreatedAt, &e.UpdatedAt); err != nil {
		return nil, err
	}
	e.Company, e.Department, e.Position = company.String, department.String, position.String
	e.Email, e.Mobile, e.Remark = email.String, mobile.String, remark.String
	if hire.Valid {
		e.HireDate = &hire.String
	}
	if separation.Valid {
		e.SeparationDate = &separation.String
	}
	if synced.Valid {
		e.LDAPSyncedAt = &synced.String
	}
	return &e, nil
}

// GetEmployeeByNo 按工号查询（工号 = LDAP uid）。
func (s *Store) GetEmployeeByNo(no string) (*Employee, error) {
	row := s.DB.QueryRow("SELECT "+employeeColumns+" FROM employees WHERE employee_no = ?", no)
	var e Employee
	var company, department, position, email, mobile, remark sql.NullString
	var hire, separation, synced sql.NullString
	if err := row.Scan(&e.ID, &e.EmployeeNo, &e.Name, &company, &department, &position,
		&email, &mobile, &e.EmploymentStatus, &hire, &separation, &remark,
		&synced, &e.LDAPSyncStatus, &e.CreatedAt, &e.UpdatedAt); err != nil {
		return nil, err
	}
	e.Company, e.Department, e.Position = company.String, department.String, position.String
	e.Email, e.Mobile, e.Remark = email.String, mobile.String, remark.String
	if hire.Valid {
		e.HireDate = &hire.String
	}
	if separation.Valid {
		e.SeparationDate = &separation.String
	}
	if synced.Valid {
		e.LDAPSyncedAt = &synced.String
	}
	return &e, nil
}

// employeeWritable 可写字段白名单。注意：employee_no 不在其中——工号建档后不可改。
var employeeWritable = map[string]string{
	"name": "name", "company": "company", "department": "department",
	"position": "position", "email": "email", "mobile": "mobile",
	"employment_status": "employment_status", "hire_date": "hire_date",
	"separation_date": "separation_date", "remark": "remark",
}

// CreateEmployee 新建员工档案。
func (s *Store) CreateEmployee(e *Employee) (int64, error) {
	if strings.TrimSpace(e.EmployeeNo) == "" || strings.TrimSpace(e.Name) == "" {
		return 0, fmt.Errorf("工号和姓名不能为空")
	}
	if e.EmploymentStatus == "" {
		e.EmploymentStatus = "在职"
	}
	res, err := s.DB.Exec(`INSERT INTO employees
		(employee_no, name, company, department, position, email, mobile,
		 employment_status, hire_date, separation_date, remark, ldap_sync_status)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		e.EmployeeNo, e.Name, nullIfEmpty(e.Company), nullIfEmpty(e.Department),
		nullIfEmpty(e.Position), nullIfEmpty(e.Email), nullIfEmpty(e.Mobile),
		e.EmploymentStatus, nullIfEmptyPtr(e.HireDate), nullIfEmptyPtr(e.SeparationDate),
		nullIfEmpty(e.Remark), "pending")
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateEmployee 修改档案。工号不可改，ldap_* 字段由同步服务独占更新。
func (s *Store) UpdateEmployee(id int64, body map[string]any) error {
	sets, args := []string{}, []any{}
	for key, col := range employeeWritable {
		if v, ok := body[key]; ok {
			sets = append(sets, col+" = ?")
			args = append(args, nullIfEmpty(toString(v)))
		}
	}
	if len(sets) == 0 {
		return fmt.Errorf("没有可更新的字段")
	}
	sets = append(sets, "ldap_sync_status = 'pending'")
	args = append(args, id)
	_, err := s.DB.Exec("UPDATE employees SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...)
	return err
}

// SetSyncResult 记录同步结果。status 为 synced/disabled/failed，成功时更新 synced_at。
func (s *Store) SetSyncResult(id int64, status string, success bool) error {
	if success {
		_, err := s.DB.Exec(`UPDATE employees SET ldap_sync_status = ?, ldap_synced_at = NOW() WHERE id = ?`, status, id)
		return err
	}
	_, err := s.DB.Exec(`UPDATE employees SET ldap_sync_status = 'failed' WHERE id = ?`, id)
	return err
}

// AddSyncLog 写同步审计日志。
func (s *Store) AddSyncLog(employeeNo, action, result, message string) error {
	_, err := s.DB.Exec(`INSERT INTO ldap_sync_log (employee_no, action, result, message) VALUES (?,?,?,?)`,
		nullIfEmpty(employeeNo), action, result, message)
	return err
}

// ListSyncLogs 查询最近的同步日志，始终返回空数组而非 null。
func (s *Store) ListSyncLogs(limit, offset int) ([]SyncLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.DB.Query(`SELECT id, employee_no, action, result, message, created_at
		FROM ldap_sync_log ORDER BY id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SyncLog{}
	for rows.Next() {
		var l SyncLog
		var no, msg sql.NullString
		if err := rows.Scan(&l.ID, &no, &l.Action, &l.Result, &msg, &l.CreatedAt); err != nil {
			return nil, err
		}
		l.EmployeeNo, l.Message = no.String, msg.String
		out = append(out, l)
	}
	return out, rows.Err()
}

// CountSyncLogs 统计同步日志总数。
func (s *Store) CountSyncLogs() (int, error) {
	var n int
	err := s.DB.QueryRow("SELECT COUNT(*) FROM ldap_sync_log").Scan(&n)
	return n, err
}

// Dashboard 返回概览统计。
func (s *Store) Dashboard() (map[string]any, error) {
	out := map[string]any{}
	queries := map[string]string{
		"total":   "SELECT COUNT(*) FROM employees",
		"active":  "SELECT COUNT(*) FROM employees WHERE employment_status = '在职'",
		"left":    "SELECT COUNT(*) FROM employees WHERE employment_status = '离职'",
		"synced":  "SELECT COUNT(*) FROM employees WHERE ldap_sync_status = 'synced'",
		"failed":  "SELECT COUNT(*) FROM employees WHERE ldap_sync_status = 'failed'",
		"pending": "SELECT COUNT(*) FROM employees WHERE ldap_sync_status = 'pending'",
	}
	for key, q := range queries {
		var n int
		if err := s.DB.QueryRow(q).Scan(&n); err != nil {
			return nil, err
		}
		out[key] = n
	}
	return out, nil
}

// nullIfEmpty 把空字符串转成 nil，写入可空列。
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullIfEmptyPtr 处理可空日期字段（*string）。
func nullIfEmptyPtr(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

// toString 把 JSON 解码后的值转成字符串，兼容前端传 null / 数字日期。
func toString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return fmt.Sprintf("%v", x)
	default:
		return fmt.Sprintf("%v", x)
	}
}
