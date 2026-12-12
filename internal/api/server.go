// Package api 对前端提供 HTTP JSON API。前端静态文件由 Nginx 托管，/hrms/api 反向代理到本服务。
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hrms/internal/auth"
	"hrms/internal/config"
	"hrms/internal/ldap"
	"hrms/internal/store"
)

// Server HTTP API 服务。
type Server struct {
	http     *http.Server
	store    *store.Store
	auth     *auth.Manager
	ldapCfg  config.LDAPConfig
	provider string
}

// Start 启动 API 服务（非阻塞，返回后可 defer Stop）。
func Start(cfg *config.Config, st *store.Store, mgr *auth.Manager) (*Server, error) {
	ln, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		return nil, fmt.Errorf("监听 %s 失败: %w", cfg.Server.Listen, err)
	}
	s := &Server{store: st, auth: mgr, ldapCfg: cfg.LDAP, provider: mgr.ProviderName()}
	s.http = &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("HRMS API 监听 %s（认证后端: %s，LDAP 同步: %v）",
			cfg.Server.Listen, s.provider, cfg.LDAP.Enabled)
		if err := s.http.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("HTTP 服务异常退出: %v", err)
		}
	}()
	return s, nil
}

// Stop 停止服务。
func (s *Server) Stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.http.Shutdown(ctx)
}

const apiBase = "/hrms/api/v1/"

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(apiBase+"health", s.handleHealth)
	mux.HandleFunc(apiBase+"auth/status", s.handleAuthStatus)
	mux.HandleFunc(apiBase+"auth/login", s.handleLogin)

	guard := s.requireAuth
	mux.Handle(apiBase+"auth/logout", guard(http.HandlerFunc(s.handleLogout)))
	mux.Handle(apiBase+"auth/me", guard(http.HandlerFunc(s.handleMe)))
	mux.Handle(apiBase+"dashboard", guard(http.HandlerFunc(s.handleDashboard)))
	mux.Handle(apiBase+"employees", guard(http.HandlerFunc(s.handleEmployees)))
	mux.Handle(apiBase+"employees/", guard(http.HandlerFunc(s.handleEmployees)))
	mux.Handle(apiBase+"ldap/test", guard(http.HandlerFunc(s.handleLDAPTest)))
	mux.Handle(apiBase+"ldap/sync-all", guard(http.HandlerFunc(s.handleSyncAll)))
	mux.Handle(apiBase+"ldap/logs", guard(http.HandlerFunc(s.handleLogs)))
	return mux
}

// authContextKey 登录用户名在请求上下文中的键。
type authContextKey struct{}

// requireAuth 校验 Bearer 令牌。未启用认证时放行。
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.Enabled() {
			next.ServeHTTP(w, r)
			return
		}
		username, _, ok := s.auth.Validate(bearerToken(r))
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="hrms"`)
			writeError(w, http.StatusUnauthorized, "未登录或登录已过期")
			return
		}
		ctx := context.WithValue(r.Context(), authContextKey{}, username)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "time": time.Now()})
}

type authStatusResponse struct {
	Enabled       bool   `json:"enabled"`
	Provider      string `json:"provider"`
	UserCount     int    `json:"user_count"`
	Authenticated bool   `json:"authenticated"`
	Username      string `json:"username,omitempty"`
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	resp := authStatusResponse{
		Enabled: s.auth.Enabled(), Provider: s.provider, UserCount: s.auth.UserCount(),
	}
	if username, _, ok := s.auth.Validate(bearerToken(r)); ok {
		resp.Authenticated = true
		resp.Username = username
	}
	writeJSON(w, http.StatusOK, resp)
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
type loginResponse struct {
	Username  string    `json:"username"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodPost) {
		return
	}
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	ok, err := s.auth.Authenticate(strings.TrimSpace(req.Username), req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "账号或密码错误")
		return
	}
	token, expiresAt, err := s.auth.StartSession(req.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{Username: req.Username, Token: token, ExpiresAt: expiresAt})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodPost) {
		return
	}
	s.auth.Logout(bearerToken(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	username, _ := r.Context().Value(authContextKey{}).(string)
	writeJSON(w, http.StatusOK, map[string]any{"username": username})
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	data, err := s.store.Dashboard()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	data["ldap_enabled"] = s.ldapCfg.Enabled
	writeJSON(w, http.StatusOK, data)
}

// handleEmployees 分发 /employees[/{id}[/sync]]。
func (s *Server) handleEmployees(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, apiBase), "/")
	parts := []string{}
	if rest != "" {
		parts = strings.Split(rest, "/")
	}
	if len(parts) == 0 || len(parts) > 3 {
		writeError(w, http.StatusNotFound, "未知路径")
		return
	}
	if parts[0] != "employees" {
		writeError(w, http.StatusNotFound, "未知资源")
		return
	}
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			s.listEmployees(w, r)
		case http.MethodPost:
			s.createEmployee(w, r)
		default:
			writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
		}
		return
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "非法 ID")
		return
	}
	if len(parts) == 3 && parts[2] == "sync" && r.Method == http.MethodPost {
		s.syncByID(w, id)
		return
	}
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "未知路径")
		return
	}
	switch r.Method {
	case http.MethodGet:
		e, err := s.store.GetEmployee(id)
		if err != nil {
			writeError(w, http.StatusNotFound, "员工不存在")
			return
		}
		writeJSON(w, http.StatusOK, e)
	case http.MethodPut:
		s.updateEmployee(w, r, id)
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

func (s *Server) listEmployees(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	f := store.EmployeeFilter{
		Q: q.Get("q"), Status: q.Get("status"), Company: q.Get("company"),
		Department: q.Get("department"), Limit: limit, Offset: offset,
	}
	list, err := s.store.ListEmployees(f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	total, err := s.store.CountEmployees(f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "total": total})
}

// employeeFromBody 从 JSON 对象构造员工，只接收已知字段。
func employeeFromBody(body map[string]any) *store.Employee {
	get := func(key string) string {
		if v, ok := body[key]; ok {
			return stringValue(v)
		}
		return ""
	}
	date := func(key string) *string {
		v := strings.TrimSpace(get(key))
		if v == "" {
			return nil
		}
		return &v
	}
	return &store.Employee{
		EmployeeNo: strings.TrimSpace(get("employee_no")),
		Name:       strings.TrimSpace(get("name")),
		Company:    get("company"), Department: get("department"),
		Position:   get("position"), Email: get("email"), Mobile: get("mobile"),
		EmploymentStatus: get("employment_status"), HireDate: date("hire_date"),
		SeparationDate: date("separation_date"), Remark: get("remark"),
	}
}

func (s *Server) createEmployee(w http.ResponseWriter, r *http.Request) {
	body, err := decodeMap(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	e := employeeFromBody(body)
	if e.EmployeeNo == "" || e.Name == "" {
		writeError(w, http.StatusBadRequest, "工号和姓名不能为空")
		return
	}
	id, err := s.store.CreateEmployee(e)
	if err != nil {
		writeError(w, http.StatusBadRequest, "建档失败: "+err.Error())
		return
	}
	e.ID = id
	warning := s.syncAndLog(e)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "ldap_warning": warning})
}

func (s *Server) updateEmployee(w http.ResponseWriter, r *http.Request, id int64) {
	old, err := s.store.GetEmployee(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "员工不存在")
		return
	}
	body, err := decodeMap(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if v, ok := body["employee_no"]; ok && stringValue(v) != old.EmployeeNo {
		writeError(w, http.StatusBadRequest, "工号是 LDAP uid，建档后不可修改")
		return
	}
	if err := s.store.UpdateEmployee(id, body); err != nil {
		writeError(w, http.StatusBadRequest, "更新失败: "+err.Error())
		return
	}
	e, err := s.store.GetEmployee(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	warning := s.syncAndLog(e)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ldap_warning": warning})
}

func (s *Server) handleLDAPTest(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodPost) {
		return
	}
	msg, err := ldap.Test(s.ldapCfg)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg})
}

func (s *Server) handleSyncAll(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodPost) {
		return
	}
	employees, err := s.store.ListEmployees(store.EmployeeFilter{Limit: 200})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	client, err := ldap.Dial(s.ldapCfg)
	if err != nil {
		_ = s.store.AddSyncLog("", "reconcile", "failed", err.Error())
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer client.Close()
	success, failures := client.SyncEmployees(employees)
	for _, msg := range failures {
		_ = s.store.AddSyncLog("", "reconcile", "failed", msg)
	}
	// 成功项逐条更新同步时间；失败项标 failed。
	for _, e := range employees {
		failed := false
		for _, msg := range failures {
			if strings.HasPrefix(msg, e.EmployeeNo+":") {
				failed = true
				break
			}
		}
		if failed {
			_ = s.store.SetSyncResult(e.ID, "", false)
			continue
		}
		status := "synced"
		if e.EmploymentStatus == "离职" {
			status = "disabled"
		}
		_ = s.store.SetSyncResult(e.ID, status, true)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total": len(employees), "success": success, "failed": len(failures), "errors": failures,
	})
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	logs, err := s.store.ListSyncLogs(limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	total, err := s.store.CountSyncLogs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": logs, "total": total})
}

// syncAndLog 单条同步。失败只记日志并返回警告文本，不阻断本地业务。
func (s *Server) syncAndLog(e *store.Employee) string {
	client, err := ldap.Dial(s.ldapCfg)
	if err != nil {
		_ = s.store.AddSyncLog(e.EmployeeNo, "sync", "failed", err.Error())
		_ = s.store.SetSyncResult(e.ID, "", false)
		return err.Error()
	}
	defer client.Close()
	action, err := client.Sync(e)
	if err != nil {
		_ = s.store.AddSyncLog(e.EmployeeNo, action, "failed", err.Error())
		_ = s.store.SetSyncResult(e.ID, "", false)
		return err.Error()
	}
	status := "synced"
	if action == "disable" {
		status = "disabled"
	}
	_ = s.store.AddSyncLog(e.EmployeeNo, action, "success", "已同步到 LDAP")
	_ = s.store.SetSyncResult(e.ID, status, true)
	return ""
}

func (s *Server) syncByID(w http.ResponseWriter, id int64) {
	e, err := s.store.GetEmployee(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "员工不存在")
		return
	}
	warning := s.syncAndLog(e)
	writeJSON(w, http.StatusOK, map[string]any{"ok": warning == "", "ldap_warning": warning})
}

// allowMethod 校验 HTTP 方法，错误时写入响应。
func allowMethod(w http.ResponseWriter, r *http.Request, want string) bool {
	if r.Method == want {
		return true
	}
	writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	return false
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	return dec.Decode(dst)
}

func decodeMap(r *http.Request) (map[string]any, error) {
	var body map[string]any
	err := decodeJSON(r, &body)
	return body, err
}

func stringValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', 0, 64)
	default:
		return fmt.Sprintf("%v", x)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}
