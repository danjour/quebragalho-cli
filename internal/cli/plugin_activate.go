package cli

import (
	"fmt"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
	"github.com/quebragalho-dev/quebragalho-cli/internal/hooks"
	"github.com/quebragalho-dev/quebragalho-cli/internal/plugins"
	"github.com/quebragalho-dev/quebragalho-cli/internal/skills"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

type pluginActivation struct {
	hooks      []hooks.Definition
	skillRoots []string
	trustSkip
}

func activatePlugins(workspaceRoot string, registry *tools.Registry, deps appDeps, stderr io.Writer, format execOutputFormat, trustRoot string, runners ...*execution.Runner) pluginActivation {
	return activatePluginsWithView(workspaceRoot, registry, deps.pluginView(), stderr, format, trustRoot, runners...)
}

func projectPluginsDirExists(workspaceRoot string) bool {
	if workspaceRoot == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(workspaceRoot, ".qg", "plugins"))
	return err == nil && info.IsDir()
}

func (a pluginActivation) skillInfos(defaultDir string) []agent.SkillInfo {
	merged, _ := plugins.MergedSkills(defaultDir, a.skillRoots)
	merged = skills.MergeBuiltinsListed(merged)
	if len(merged) == 0 {
		return nil
	}
	infos := make([]agent.SkillInfo, 0, len(merged))
	for _, skill := range merged {
		name := strings.TrimSpace(skill.Name)
		if name == "" {
			continue
		}
		infos = append(infos, agent.SkillInfo{Name: name, Description: strings.TrimSpace(skill.Description), Environments: skill.Environments})
	}
	return infos
}

func formatLoadDiagnostic(diagnostic plugins.Diagnostic) string {
	message := fmt.Sprintf("[%s] %s", diagnostic.Kind, diagnostic.Message)
	locator := diagnostic.ManifestPath
	if locator == "" {
		locator = diagnostic.PluginPath
	}
	if locator == "" {
		locator = diagnostic.PluginID
	}
	if locator != "" {
		message += " (" + locator + ")"
	}
	return message
}

func writePluginActivationWarning(stderr io.Writer, format execOutputFormat, message string) {
	if stderr == nil {
		return
	}
	if format == execOutputJSON || format == execOutputStreamJSON {
		_, _ = fmt.Fprintf(stderr, "[qg] WARNING: plugin activation: %s\n", message)
		return
	}
	_, _ = fmt.Fprint(stderr, helpText(i18n.CLIErrorPluginActivation, message))
}
