package gitops

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"bugflow/internal/settings"
)

// ModuleManifest represents the subset of project module.yaml fields BugFlow
// reads for slot registration and post-create verification.
type ModuleManifest struct {
	Slug         string            `yaml:"slug"`
	Slot         int               `yaml:"slot"`
	Database     string            `yaml:"database"`
	Repositories []string          `yaml:"repositories"`
	Branches     map[string]string `yaml:"branches"`
	Ports        struct {
		Frontend int `yaml:"frontend"`
		Backend  int `yaml:"backend"`
	} `yaml:"ports"`
}

// ParseModuleManifest reads and decodes a project module.yaml file.
func ParseModuleManifest(path string) (*ModuleManifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m ModuleManifest
	if err := yaml.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	m.Slug = strings.TrimSpace(m.Slug)
	m.Database = strings.TrimSpace(m.Database)
	for i := range m.Repositories {
		m.Repositories[i] = strings.TrimSpace(m.Repositories[i])
	}
	if m.Branches != nil {
		trimmed := make(map[string]string, len(m.Branches))
		for k, v := range m.Branches {
			trimmed[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
		m.Branches = trimmed
	}
	return &m, nil
}

// RegisteredSlot describes a slot registered by an external project worktree
// under .worktrees/<slug>/module.yaml.
type RegisteredSlot struct {
	Slot        int    `json:"slot"`
	Slug        string `json:"slug"`
	ModuleFile  string `json:"module_file"`
	PreviewPort int    `json:"preview_port,omitempty"`
	BackendPort int    `json:"backend_port,omitempty"`
	DBName      string `json:"db_name,omitempty"`
}

// RegistrySnapshot is the result of scanning project module.yaml files.
type RegistrySnapshot struct {
	BySlot   map[int]RegisteredSlot `json:"by_slot"`
	Warnings []string               `json:"warnings"`
}

// Owner returns the registered slug for a slot, if any.
func (r RegistrySnapshot) Owner(slot int) string {
	if r.BySlot == nil {
		return ""
	}
	return r.BySlot[slot].Slug
}

// ForSlot returns the registration for a slot.
func (r RegistrySnapshot) ForSlot(slot int) (RegisteredSlot, bool) {
	if r.BySlot == nil {
		return RegisteredSlot{}, false
	}
	reg, ok := r.BySlot[slot]
	return reg, ok
}

func registryGlob(s settings.BusinessSettings) string {
	root := strings.TrimSpace(s.ProjectRoot)
	if root == "" {
		return ""
	}
	tpl := strings.TrimSpace(s.WorktreeDirTemplate)
	if tpl == "" {
		tpl = "{root}/.worktrees/{slug}"
	}
	dir := strings.ReplaceAll(tpl, "{root}", root)
	dir = strings.ReplaceAll(dir, "{slug}", "*")
	if !strings.Contains(dir, "*") {
		dir = filepath.Join(root, ".worktrees", "*")
	}
	return filepath.Join(dir, "module.yaml")
}

// ReadProjectRegistry scans the project worktrees' module.yaml files and maps
// registered slots to their owning slugs. Missing, unreadable, malformed or
// incomplete manifests are skipped and reported as warnings; they never block
// allocation or crash health refresh.
func ReadProjectRegistry(s settings.BusinessSettings) RegistrySnapshot {
	snap := RegistrySnapshot{BySlot: map[int]RegisteredSlot{}, Warnings: []string{}}
	pattern := registryGlob(s)
	if pattern == "" {
		return snap
	}
	files, err := filepath.Glob(pattern)
	if err != nil {
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("扫描项目槽位登记失败（%s）: %v", pattern, err))
		return snap
	}
	sort.Strings(files)
	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("忽略无法读取的项目槽位登记 %s: %v", f, err))
			continue
		}
		if info.IsDir() {
			continue
		}
		m, err := ParseModuleManifest(f)
		if err != nil {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("忽略损坏的项目槽位登记 %s: %v", f, err))
			continue
		}
		if m.Slug == "" || m.Slot == 0 {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("忽略缺少 slug/slot 的项目槽位登记 %s", f))
			continue
		}
		if m.Slot < 1 || m.Slot > 5 {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("忽略槽位号非法的项目槽位登记 %s（slot=%d，仅支持 1–5）", f, m.Slot))
			continue
		}
		reg := RegisteredSlot{
			Slot:        m.Slot,
			Slug:        m.Slug,
			ModuleFile:  f,
			PreviewPort: m.Ports.Frontend,
			BackendPort: m.Ports.Backend,
			DBName:      m.Database,
		}
		if prev, ok := snap.BySlot[m.Slot]; ok {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("槽位 %d 重复登记于 %s 与 %s，保留 %s", m.Slot, prev.ModuleFile, f, prev.Slug))
			continue
		}
		snap.BySlot[m.Slot] = reg
	}
	return snap
}
