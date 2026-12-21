package config

import (
	"fmt"
	"sort"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodelref"
)

const (
	RoleTask       = "task"
	RolePlan       = "plan"
	RoleCompaction = "compaction"
	RoleSpec       = "spec"
	RoleBTW        = "btw"
	RoleFast       = "fast"
)

type RoleDefinition struct {
	Name        string
	Label       string
	Description string
}

var knownRoles = []RoleDefinition{
	{
		Name:        RoleTask,
		Label:       "Task",
		Description: "Modelo dedicado para delegação de tasks e subagentes (Task e swarm).",
	},
	{
		Name:        RolePlan,
		Label:       "Plan",
		Description: "Modelo dedicado para planejamento (qg exec --plan / /plan).",
	},
	{
		Name:        RoleCompaction,
		Label:       "Compaction",
		Description: "Modelo dedicado para sumários de compactação de contexto.",
	},
	{
		Name:        RoleSpec,
		Label:       "Spec",
		Description: "Modelo dedicado para rascunho de specs (qg exec --use-spec / /spec).",
	},
	{
		Name:        RoleBTW,
		Label:       "BTW",
		Description: "Modelo dedicado para conversas paralelas /btw.",
	},
	{
		Name:        RoleFast,
		Label:       "Fast",
		Description: "Modelo leve para tarefas auxiliares (ex.: título automático da sessão).",
	},
}

// DescriptionText returns the localized description for the role. It
// delegates to RoleDescription so every known role (not just task) gets
// its translated text, falling back to the definition's own Description
// for roles without a translation entry.
func (r RoleDefinition) DescriptionText() string {
	if text := RoleDescription(r.Name); text != "" {
		return text
	}
	return r.Description
}

func KnownRoles() []RoleDefinition {
	out := make([]RoleDefinition, len(knownRoles))
	copy(out, knownRoles)
	return out
}

func KnownRoleNames() []string {
	names := make([]string, len(knownRoles))
	for i, role := range knownRoles {
		names[i] = role.Name
	}
	return names
}

func NormalizeRoleName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func LookupRole(name string) (RoleDefinition, bool) {
	normalized := NormalizeRoleName(name)
	for _, role := range knownRoles {
		if role.Name == normalized {
			return role, true
		}
	}
	return RoleDefinition{}, false
}

func IsValidRole(name string) bool {
	_, ok := LookupRole(name)
	return ok
}

var roleDescriptionKeys = map[string]i18n.Key{
	RoleTask:       i18n.CLIOutputRolesTaskDescription,
	RolePlan:       i18n.CLIOutputRolesPlanDescription,
	RoleCompaction: i18n.CLIOutputRolesCompactionDescription,
	RoleSpec:       i18n.CLIOutputRolesSpecDescription,
	RoleBTW:        i18n.CLIOutputRolesBTWDescription,
	RoleFast:       i18n.CLIOutputRolesFastDescription,
}

func RoleDescription(name string) string {
	def, ok := LookupRole(name)
	if !ok {
		return ""
	}
	if key, ok := roleDescriptionKeys[def.Name]; ok {
		if text := i18n.T(key); text != string(key) {
			return text
		}
	}
	return def.Description
}

func ValidateRoleModelRef(raw string) error {
	model := strings.TrimSpace(raw)
	if model == "" {
		return nil
	}
	if !strings.Contains(model, "/") {
		return nil
	}
	head, _, ok := providermodelref.Cut(model)
	if !ok {
		return fmt.Errorf("invalid model reference %q: expected model or provider/model", raw)
	}
	if !providermodelref.ValidProviderName(head) {
		return fmt.Errorf("invalid provider prefix %q in model reference %q", head, raw)
	}
	return nil
}

func NormalizeModelRoles(roles map[string]string) map[string]string {
	if len(roles) == 0 {
		return nil
	}
	normalized := make(map[string]string, len(roles))
	for rawRole, rawModel := range roles {
		role := NormalizeRoleName(rawRole)
		model := strings.TrimSpace(rawModel)
		if role == "" || model == "" {
			continue
		}
		if _, duplicate := normalized[role]; duplicate {
			return nil
		}
		normalized[role] = model
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func CloneModelRoles(roles map[string]string) map[string]string {
	return NormalizeModelRoles(roles)
}

func ValidateModelRoles(roles map[string]string) error {
	if len(roles) == 0 {
		return nil
	}
	keys := make([]string, 0, len(roles))
	for key := range roles {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	seen := make(map[string]string, len(keys))
	for _, rawRole := range keys {
		role := NormalizeRoleName(rawRole)
		if role == "" {
			return fmt.Errorf("role name cannot be empty")
		}
		if !IsValidRole(role) {
			return fmt.Errorf("unknown role %q (valid roles: %s)", rawRole, strings.Join(KnownRoleNames(), ", "))
		}
		if previous, duplicate := seen[role]; duplicate {
			return fmt.Errorf("duplicate role %q: keys %q and %q", role, previous, rawRole)
		}
		seen[role] = rawRole
		if err := ValidateRoleModelRef(roles[rawRole]); err != nil {
			return fmt.Errorf("role %q: %w", role, err)
		}
	}
	return nil
}
