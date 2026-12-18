package store

import (
	"database/sql"
	"encoding/json"
)

// Project is a configured target project adapter.
type Project struct {
	ID        int64          `json:"id"`
	Name      string         `json:"name"`
	Key       string         `json:"project_key"`
	RootPath  string         `json:"root_path"`
	Config    string         `json:"-"`
	ConfigMap map[string]any `json:"config"`
	IsDefault bool           `json:"is_default"`
	Enabled   bool           `json:"enabled"`
	CreatedAt string         `json:"created_at"`
	UpdatedAt string         `json:"updated_at"`
}

// ProjectConfigVersion records a saved project adapter configuration snapshot.
type ProjectConfigVersion struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	Version   int    `json:"version"`
	Config    string `json:"config"`
	CreatedBy string `json:"created_by"`
	CreatedAt string `json:"created_at"`
}

func scanProject(sc interface{ Scan(...any) error }) (*Project, error) {
	p := &Project{}
	var def, enabled int
	if err := sc.Scan(&p.ID, &p.Name, &p.Key, &p.RootPath, &p.Config, &def, &enabled, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	p.IsDefault = def != 0
	p.Enabled = enabled != 0
	p.ConfigMap = map[string]any{}
	if p.Config != "" {
		_ = json.Unmarshal([]byte(p.Config), &p.ConfigMap)
	}
	return p, nil
}

func (s *Store) ensureDefaultProject() error {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM projects`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	now := Now()
	_, err := s.db.Exec(`INSERT INTO projects(name, project_key, root_path, config, is_default, enabled, created_at, updated_at) VALUES(?,?,?,?,1,1,?,?)`,
		"默认项目", "default", "", "{}", now, now)
	return err
}

func (s *Store) ListProjects() ([]*Project, error) {
	rows, err := s.db.Query(`SELECT id, name, project_key, root_path, config, is_default, enabled, created_at, updated_at FROM projects ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetProject(id int64) (*Project, error) {
	p, err := scanProject(s.db.QueryRow(`SELECT id, name, project_key, root_path, config, is_default, enabled, created_at, updated_at FROM projects WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return p, err
}

func (s *Store) GetDefaultProject() (*Project, error) {
	p, err := scanProject(s.db.QueryRow(`SELECT id, name, project_key, root_path, config, is_default, enabled, created_at, updated_at FROM projects WHERE is_default=1 ORDER BY id LIMIT 1`))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return p, err
}

func (s *Store) CreateProject(p *Project, actor string) (*Project, error) {
	now := Now()
	if p.Config == "" {
		p.Config = "{}"
	}
	res, err := s.db.Exec(`INSERT INTO projects(name, project_key, root_path, config, is_default, enabled, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?)`,
		p.Name, p.Key, p.RootPath, p.Config, boolInt(p.IsDefault), boolInt(p.Enabled), now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	p.ID = id
	p.CreatedAt, p.UpdatedAt = now, now
	_ = s.AddProjectConfigVersion(id, p.Config, actor)
	return p, nil
}

func (s *Store) UpdateProject(p *Project, actor string) (*Project, error) {
	now := Now()
	if p.Config == "" {
		p.Config = "{}"
	}
	_, err := s.db.Exec(`UPDATE projects SET name=?, project_key=?, root_path=?, config=?, is_default=?, enabled=?, updated_at=? WHERE id=?`,
		p.Name, p.Key, p.RootPath, p.Config, boolInt(p.IsDefault), boolInt(p.Enabled), now, p.ID)
	if err != nil {
		return nil, err
	}
	p.UpdatedAt = now
	_ = s.AddProjectConfigVersion(p.ID, p.Config, actor)
	return p, nil
}

func (s *Store) AddProjectConfigVersion(projectID int64, config, createdBy string) error {
	var ver int
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(version),0) FROM project_config_versions WHERE project_id=?`, projectID).Scan(&ver); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT INTO project_config_versions(project_id, version, config, created_by, created_at) VALUES(?,?,?,?,?)`,
		projectID, ver+1, config, createdBy, Now())
	return err
}

func (s *Store) ListProjectConfigVersions(projectID int64, limit int) ([]ProjectConfigVersion, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.db.Query(`SELECT id, project_id, version, config, created_by, created_at FROM project_config_versions WHERE project_id=? ORDER BY version DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProjectConfigVersion{}
	for rows.Next() {
		var v ProjectConfigVersion
		if err := rows.Scan(&v.ID, &v.ProjectID, &v.Version, &v.Config, &v.CreatedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
