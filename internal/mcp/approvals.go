package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/fsutil"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/userdirs"
)

type ProjectApproval struct {
	ProjectRoot string
	ServerName  string
	Identity    string
}

type ProjectApprovals struct {
	path     string
	projects map[string]map[string]string
}

func OpenProjectApprovals() (*ProjectApprovals, error) {
	path, err := projectApprovalsPath()
	if err != nil {
		return nil, err
	}
	store := &ProjectApprovals{path: path, projects: make(map[string]map[string]string)}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return store, nil
		}
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return store, nil
	}
	var raw struct {
		Projects map[string]map[string]string `json:"projects"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	if raw.Projects != nil {
		store.projects = raw.Projects
	}
	return store, nil
}

func projectApprovalsPath() (string, error) {
	root, err := userStateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "qg", "mcp_approvals.json"), nil
}

func userStateDir() (string, error) {
	return userdirs.StateHome(userdirs.MapEnvironment(nil), userdirs.StateModeMCPApprovals)
}

func (store *ProjectApprovals) Approve(approval ProjectApproval) error {
	if store == nil {
		return fmt.Errorf("mcp project approvals store is required")
	}
	unlock, err := config.LockFile(store.path)
	if err != nil {
		return err
	}
	defer func() { _ = unlock() }()
	if err := store.reload(); err != nil {
		return err
	}
	if store.projects == nil {
		store.projects = make(map[string]map[string]string)
	}
	servers, ok := store.projects[approval.ProjectRoot]
	if !ok || servers == nil {
		servers = make(map[string]string)
		store.projects[approval.ProjectRoot] = servers
	}
	servers[approval.ServerName] = approval.Identity
	return store.save()
}

func (store *ProjectApprovals) reload() error {
	reset := func() {
		store.projects = make(map[string]map[string]string)
	}
	data, err := os.ReadFile(store.path)
	if err != nil {
		if os.IsNotExist(err) {
			reset()
			return nil
		}
		return err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		reset()
		return nil
	}
	var raw struct {
		Projects map[string]map[string]string `json:"projects"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	reset()
	if raw.Projects != nil {
		store.projects = raw.Projects
	}
	return nil
}

func (store *ProjectApprovals) IsApproved(approval ProjectApproval) bool {
	if store == nil || approval.Identity == "" {
		return false
	}
	servers, ok := store.projects[approval.ProjectRoot]
	if !ok {
		return false
	}
	approved, ok := servers[approval.ServerName]
	return ok && approved == approval.Identity
}

func (store *ProjectApprovals) save() error {
	data, err := json.MarshalIndent(struct {
		Projects map[string]map[string]string `json:"projects"`
	}{Projects: store.projects}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(store.path), 0o700); err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomically(store.path, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return nil
}

type ApprovalPendingError struct {
	Server  string
	Project string
}

func (err *ApprovalPendingError) Error() string {
	if strings.TrimSpace(err.Project) != "" {
		return i18n.T(i18n.FinalMCPApprovalPendingProject, err.Server, err.Project, err.Server)
	}
	return i18n.T(i18n.FinalMCPApprovalPending, err.Server, err.Server)
}

func FilterUnapproved(servers []Server, projectRoot string, approvals *ProjectApprovals) ([]Server, []SkippedServer) {
	kept := make([]Server, 0, len(servers))
	var skipped []SkippedServer
	for _, server := range servers {
		if !server.ProjectConfigured {
			kept = append(kept, server)
			continue
		}
		if approvals != nil && approvals.IsApproved(ProjectApproval{ProjectRoot: projectRoot, ServerName: server.Name, Identity: server.Identity}) {
			kept = append(kept, server)
			continue
		}
		skipped = append(skipped, SkippedServer{
			Name: server.Name,
			Err:  &ApprovalPendingError{Server: server.Name, Project: projectRoot},
		})
	}
	return kept, skipped
}
