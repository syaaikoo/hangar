package db

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store wraps the SQLite database.
type Store struct {
	DB *sql.DB
}

// Open initialises the database, applies schema and enables sensible pragmas.
func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)", path)
	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	sqldb.SetMaxOpenConns(1) // modernc/sqlite: serialise writes, avoids SQLITE_BUSY
	sqldb.SetConnMaxLifetime(0)
	if err := sqldb.Ping(); err != nil {
		return nil, err
	}
	s := &Store{DB: sqldb}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'user',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			token TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			created_at TEXT NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS servers (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			template_id TEXT NOT NULL,
			image TEXT NOT NULL,
			container_id TEXT NOT NULL DEFAULT '',
			port INTEGER NOT NULL DEFAULT 0,
			cpu REAL NOT NULL DEFAULT 1,
			memory_mb INTEGER NOT NULL DEFAULT 1024,
			pids_limit INTEGER NOT NULL DEFAULT 256,
			env_json TEXT NOT NULL DEFAULT '{}',
			mount_path TEXT NOT NULL DEFAULT '/data',
			tty INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'stopped',
			node TEXT NOT NULL DEFAULT 'local',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS backups (
			id TEXT PRIMARY KEY,
			server_id TEXT NOT NULL,
			name TEXT NOT NULL,
			path TEXT NOT NULL,
			size INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			FOREIGN KEY(server_id) REFERENCES servers(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS activity (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id TEXT NOT NULL DEFAULT '',
			username TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL,
			detail TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_created ON activity(created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_backups_server ON backups(server_id)`,
	}
	for _, q := range stmts {
		if _, err := s.DB.Exec(q); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

// ---- Users ----

type User struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	CreatedAt    string `json:"created_at"`
}

func (s *Store) CountUsers() (int, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CreateUser(u *User) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if u.CreatedAt == "" {
		u.CreatedAt = now
	}
	_, err := s.DB.Exec(`INSERT INTO users(id,username,password_hash,role,created_at) VALUES(?,?,?,?,?)`,
		u.ID, strings.ToLower(u.Username), u.PasswordHash, u.Role, u.CreatedAt)
	return err
}

func (s *Store) UserByUsername(username string) (*User, error) {
	u := &User{}
	err := s.DB.QueryRow(`SELECT id,username,password_hash,role,created_at FROM users WHERE username=?`, strings.ToLower(username)).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

func (s *Store) UserByID(id string) (*User, error) {
	u := &User{}
	err := s.DB.QueryRow(`SELECT id,username,password_hash,role,created_at FROM users WHERE id=?`, id).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

func (s *Store) ListUsers() ([]*User, error) {
	rows, err := s.DB.Query(`SELECT id,username,password_hash,role,created_at FROM users ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u := &User{}
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateUserPassword(id, hash string) error {
	_, err := s.DB.Exec(`UPDATE users SET password_hash=? WHERE id=?`, hash, id)
	return err
}

func (s *Store) UpdateUserRole(id, role string) error {
	_, err := s.DB.Exec(`UPDATE users SET role=? WHERE id=?`, role, id)
	return err
}

func (s *Store) DeleteUser(id string) error {
	_, err := s.DB.Exec(`DELETE FROM users WHERE id=?`, id)
	return err
}

// ---- Sessions ----

func (s *Store) CreateSession(token, userID string, expires time.Time) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.DB.Exec(`INSERT INTO sessions(token,user_id,expires_at,created_at) VALUES(?,?,?,?)`,
		token, userID, expires.UTC().Format(time.RFC3339), now)
	return err
}

func (s *Store) SessionUser(token string) (*User, error) {
	var userID, expires string
	err := s.DB.QueryRow(`SELECT user_id,expires_at FROM sessions WHERE token=?`, token).Scan(&userID, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if t, perr := time.Parse(time.RFC3339, expires); perr == nil && time.Now().After(t) {
		_ = s.DeleteSession(token)
		return nil, nil
	}
	return s.UserByID(userID)
}

func (s *Store) DeleteSession(token string) error {
	_, err := s.DB.Exec(`DELETE FROM sessions WHERE token=?`, token)
	return err
}

func (s *Store) PurgeExpiredSessions() error {
	_, err := s.DB.Exec(`DELETE FROM sessions WHERE expires_at < ?`, time.Now().UTC().Format(time.RFC3339))
	return err
}

// ---- Servers ----

type Server struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	TemplateID  string  `json:"template_id"`
	Image       string  `json:"image"`
	ContainerID string  `json:"container_id"`
	Port        int     `json:"port"`
	CPU         float64 `json:"cpu"`
	MemoryMB    int64   `json:"memory_mb"`
	PidsLimit   int64   `json:"pids_limit"`
	EnvJSON     string  `json:"-"`
	MountPath   string  `json:"mount_path"`
	TTY         bool    `json:"tty"`
	Status      string  `json:"status"`
	Node        string  `json:"node"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

func (s *Store) CreateServer(sv *Server) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if sv.CreatedAt == "" {
		sv.CreatedAt = now
	}
	sv.UpdatedAt = now
	tty := 0
	if sv.TTY {
		tty = 1
	}
	_, err := s.DB.Exec(`INSERT INTO servers
		(id,name,template_id,image,container_id,port,cpu,memory_mb,pids_limit,env_json,mount_path,tty,status,node,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		sv.ID, sv.Name, sv.TemplateID, sv.Image, sv.ContainerID, sv.Port, sv.CPU, sv.MemoryMB, sv.PidsLimit,
		sv.EnvJSON, sv.MountPath, tty, sv.Status, sv.Node, sv.CreatedAt, sv.UpdatedAt)
	return err
}

func scanServer(sc interface {
	Scan(...any) error
}) (*Server, error) {
	sv := &Server{}
	var tty int
	if err := sc.Scan(&sv.ID, &sv.Name, &sv.TemplateID, &sv.Image, &sv.ContainerID, &sv.Port,
		&sv.CPU, &sv.MemoryMB, &sv.PidsLimit, &sv.EnvJSON, &sv.MountPath, &tty, &sv.Status, &sv.Node,
		&sv.CreatedAt, &sv.UpdatedAt); err != nil {
		return nil, err
	}
	sv.TTY = tty == 1
	return sv, nil
}

const serverCols = `id,name,template_id,image,container_id,port,cpu,memory_mb,pids_limit,env_json,mount_path,tty,status,node,created_at,updated_at`

func (s *Store) ListServers() ([]*Server, error) {
	rows, err := s.DB.Query(`SELECT ` + serverCols + ` FROM servers ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Server
	for rows.Next() {
		sv, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sv)
	}
	return out, rows.Err()
}

func (s *Store) ServerByID(id string) (*Server, error) {
	row := s.DB.QueryRow(`SELECT `+serverCols+` FROM servers WHERE id=?`, id)
	sv, err := scanServer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return sv, err
}

func (s *Store) ServerByName(name string) (*Server, error) {
	row := s.DB.QueryRow(`SELECT `+serverCols+` FROM servers WHERE name=?`, name)
	sv, err := scanServer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return sv, err
}

func (s *Store) UpdateServer(sv *Server) error {
	sv.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	tty := 0
	if sv.TTY {
		tty = 1
	}
	_, err := s.DB.Exec(`UPDATE servers SET name=?,container_id=?,port=?,cpu=?,memory_mb=?,pids_limit=?,env_json=?,mount_path=?,tty=?,status=?,updated_at=? WHERE id=?`,
		sv.Name, sv.ContainerID, sv.Port, sv.CPU, sv.MemoryMB, sv.PidsLimit, sv.EnvJSON, sv.MountPath, tty, sv.Status, sv.UpdatedAt, sv.ID)
	return err
}

func (s *Store) SetServerStatus(id, status string) error {
	_, err := s.DB.Exec(`UPDATE servers SET status=?, updated_at=? WHERE id=?`, status, time.Now().UTC().Format(time.RFC3339), id)
	return err
}

func (s *Store) SetServerContainer(id, containerID, status string) error {
	_, err := s.DB.Exec(`UPDATE servers SET container_id=?, status=?, updated_at=? WHERE id=?`, containerID, status, time.Now().UTC().Format(time.RFC3339), id)
	return err
}

func (s *Store) DeleteServer(id string) error {
	_, err := s.DB.Exec(`DELETE FROM servers WHERE id=?`, id)
	return err
}

// ---- Backups ----

type Backup struct {
	ID        string `json:"id"`
	ServerID  string `json:"server_id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) CreateBackup(b *Backup) error {
	if b.CreatedAt == "" {
		b.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.DB.Exec(`INSERT INTO backups(id,server_id,name,path,size,created_at) VALUES(?,?,?,?,?,?)`,
		b.ID, b.ServerID, b.Name, b.Path, b.Size, b.CreatedAt)
	return err
}

func (s *Store) ListBackups(serverID string) ([]*Backup, error) {
	var rows *sql.Rows
	var err error
	if serverID != "" {
		rows, err = s.DB.Query(`SELECT id,server_id,name,path,size,created_at FROM backups WHERE server_id=? ORDER BY created_at DESC`, serverID)
	} else {
		rows, err = s.DB.Query(`SELECT id,server_id,name,path,size,created_at FROM backups ORDER BY created_at DESC`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Backup
	for rows.Next() {
		b := &Backup{}
		if err := rows.Scan(&b.ID, &b.ServerID, &b.Name, &b.Path, &b.Size, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) BackupByID(id string) (*Backup, error) {
	b := &Backup{}
	err := s.DB.QueryRow(`SELECT id,server_id,name,path,size,created_at FROM backups WHERE id=?`, id).
		Scan(&b.ID, &b.ServerID, &b.Name, &b.Path, &b.Size, &b.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return b, err
}

func (s *Store) DeleteBackup(id string) error {
	_, err := s.DB.Exec(`DELETE FROM backups WHERE id=?`, id)
	return err
}

// ---- Activity ----

type Activity struct {
	ID        int64  `json:"id"`
	UserID    string `json:"user_id"`
	Username  string `json:"username"`
	Action    string `json:"action"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) LogActivity(userID, username, action, detail string) error {
	_, err := s.DB.Exec(`INSERT INTO activity(user_id,username,action,detail,created_at) VALUES(?,?,?,?,?)`,
		userID, username, action, detail, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) ListActivity(limit int) ([]*Activity, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.DB.Query(`SELECT id,user_id,username,action,detail,created_at FROM activity ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Activity
	for rows.Next() {
		a := &Activity{}
		if err := rows.Scan(&a.ID, &a.UserID, &a.Username, &a.Action, &a.Detail, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
