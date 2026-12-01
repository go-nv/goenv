package core

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	cmdpkg "github.com/go-nv/goenv/cmd"
	"github.com/go-nv/goenv/internal/cmdutil"
	"github.com/go-nv/goenv/internal/config"
	"github.com/spf13/cobra"
)

func newAutoCommand() *cobra.Command {
	command := &cobra.Command{
		Use:     "auto",
		Short:   "Control automatic Go version switching",
		GroupID: string(cmdpkg.GroupVersions),
		Long: `Control which project files automatically select the Go version.

All sources are enabled by default. Settings persist under GOENV_ROOT.
With no subcommand, show the current settings. With on/off and no sources,
open a selection menu. Use file names as sources, or --all (-a) for all.
GOENV_VERSION and global/system selection are never disabled.

Examples:
  goenv auto
  goenv auto off go.mod
  goenv auto off .go-version .tool-versions
  goenv auto off --all
  goenv auto on -a
  goenv auto off`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			settings, err := cmdutil.GetContexts(cmd, config.ConfigContextKey).Config.ReadAutoSettings()
			if err != nil {
				return err
			}
			for _, source := range config.AutoSources() {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", source, autoState(settings.Enabled(source)))
			}
			return nil
		},
	}
	for _, action := range []string{"on", "off"} {
		toggle := &cobra.Command{
			Use:       action + " [source ...]",
			Short:     "Turn " + action + " automatic selection from project files",
			ValidArgs: config.AutoSources(),
			Args: func(cmd *cobra.Command, args []string) error {
				for _, source := range args {
					if !slices.Contains(config.AutoSources(), source) {
						return fmt.Errorf("unknown source %q; choose from %s", source, strings.Join(config.AutoSources(), ", "))
					}
				}
				all, err := cmd.Flags().GetBool("all")
				if err != nil {
					return err
				}
				if all && len(args) > 0 {
					return fmt.Errorf("use either --all or a list of sources, not both")
				}
				return nil
			},
			RunE: runAutoToggle,
		}
		toggle.Flags().BoolP("all", "a", false, "Apply to all automatic version sources")
		command.AddCommand(toggle)
	}
	return command
}

func init() {
	cmdpkg.RootCmd.AddCommand(newAutoCommand())
}

func autoState(enabled bool) string {
	if enabled {
		return "on"
	}
	return "off"
}

func runAutoToggle(cmd *cobra.Command, sources []string) error {
	cfg := cmdutil.GetContexts(cmd, config.ConfigContextKey).Config
	settings, err := cfg.ReadAutoSettings()
	if err != nil {
		return err
	}
	all, err := cmd.Flags().GetBool("all")
	if err != nil {
		return err
	}
	if all {
		sources = config.AutoSources()
	} else if len(sources) == 0 {
		input := cmd.InOrStdin()
		file, ok := input.(*os.File)
		if !ok || !cmdutil.CanPrompt(cmdutil.NewInteractiveContext(cmd), file) {
			return fmt.Errorf("selection requires an interactive terminal; specify sources or --all")
		}
		sources, err = selectAutoSources(input, cmd.OutOrStdout(), cmd.Name(), settings)
		if err != nil {
			return err
		}
	}
	enabled := cmd.Name() == "on"
	for _, source := range sources {
		settings[source] = enabled
	}
	if err := cfg.WriteAutoSettings(settings); err != nil {
		return err
	}
	for _, source := range sources {
		fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", source, autoState(enabled))
	}
	return nil
}

// autoSelectModel is a bubbletea checklist for choosing sources to toggle.
type autoSelectModel struct {
	action    string
	sources   []string
	settings  config.AutoSettings
	checked   []bool
	cursor    int
	done      bool
	cancelled bool
}

func newAutoSelectModel(action string, settings config.AutoSettings) autoSelectModel {
	sources := config.AutoSources()
	checked := make([]bool, len(sources))
	enable := action == "on"
	for i, source := range sources {
		// Pre-select sources whose state the action would actually change.
		checked[i] = settings.Enabled(source) != enable
	}
	return autoSelectModel{action: action, sources: sources, settings: settings, checked: checked}
}

func (m autoSelectModel) Init() tea.Cmd { return nil }

func (m autoSelectModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "ctrl+c", "esc", "q":
		m.cancelled = true
		return m, tea.Quit
	case "up", "k":
		m.cursor = (m.cursor - 1 + len(m.sources)) % len(m.sources)
	case "down", "j", "tab":
		m.cursor = (m.cursor + 1) % len(m.sources)
	case "space", "x":
		m.checked[m.cursor] = !m.checked[m.cursor]
	case "a":
		all := !slices.Contains(m.checked, false)
		for i := range m.checked {
			m.checked[i] = !all
		}
	case "enter":
		m.done = true
		return m, tea.Quit
	}
	return m, nil
}

func (m autoSelectModel) View() tea.View {
	if m.done || m.cancelled {
		return tea.NewView("")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Select automatic version sources to turn %s:\n\n", m.action)
	for i, source := range m.sources {
		cursor, box := " ", "[ ]"
		if i == m.cursor {
			cursor = ">"
		}
		if m.checked[i] {
			box = "[x]"
		}
		fmt.Fprintf(&b, "%s %s %-14s (currently %s)\n", cursor, box, source, autoState(m.settings.Enabled(source)))
	}
	b.WriteString("\n↑/↓ move • space toggle • a all • enter confirm • esc cancel\n")
	return tea.NewView(b.String())
}

func (m autoSelectModel) selected() []string {
	var selected []string
	for i, source := range m.sources {
		if m.checked[i] {
			selected = append(selected, source)
		}
	}
	return selected
}

func (m autoSelectModel) result() ([]string, error) {
	if m.cancelled || !m.done {
		return nil, fmt.Errorf("selection cancelled; no settings changed")
	}
	selected := m.selected()
	if len(selected) == 0 {
		return nil, fmt.Errorf("no sources selected; no settings changed")
	}
	return selected, nil
}

func selectAutoSources(input io.Reader, output io.Writer, action string, settings config.AutoSettings) ([]string, error) {
	final, err := tea.NewProgram(newAutoSelectModel(action, settings), tea.WithInput(input), tea.WithOutput(output)).Run()
	if err != nil {
		return nil, fmt.Errorf("run selection menu: %w", err)
	}
	return final.(autoSelectModel).result()
}
