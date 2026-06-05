package ui

import (
	"fmt"
	"os"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/alexmk92/aws-login/core"
	"github.com/alexmk92/aws-login/ui/lists"
)

type roleSwitchStep int

const (
	rsStepSelect roleSwitchStep = iota
	rsStepProcessing
	rsStepDone
	rsStepQuit
)

type rsDoneMsg bool
type rsErrMsg error
type rsQuitMsg struct{}

// RoleSwitchManager drives the standalone aws-role flow. It switches identity
// using the base login session captured at aws-login time, so it never asks for
// MFA.
//
// The set of identities considered is the base login profile plus every
// assumable role, minus the one you're currently in. When exactly one other
// identity is available we toggle straight to it; when there's more than one we
// present a chooser.
type RoleSwitchManager struct {
	awsService *core.AWSService

	profile    string
	targets    []core.SwitchTarget
	selected   core.SwitchTarget
	newProfile string

	roleModel *lists.RoleListModel
	spinner   spinner.Model

	step    roleSwitchStep
	ecrAuth bool
	noRoles bool
	success bool
	err     error

	width  int
	height int
}

// StartRoleSwitch builds the role switch manager, reading the active profile
// from the environment that aws-login exported into the shell.
func StartRoleSwitch(awsService *core.AWSService) *RoleSwitchManager {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(Pink))

	return &RoleSwitchManager{
		awsService: awsService,
		profile:    os.Getenv("AWS_PROFILE"),
		spinner:    s,
		step:       rsStepSelect,
	}
}

// Init decides the flow based on how many identities are available to switch to.
func (m *RoleSwitchManager) Init() tea.Cmd {
	// The base session is what we assume from / restore, so it must exist.
	base, err := m.awsService.LoadBaseSession()
	if err != nil {
		m.err = fmt.Errorf("no active AWS session - run aws-login first")
		m.step = rsStepDone
		return func() tea.Msg { return rsQuitMsg{} }
	}

	// If the shell didn't carry AWS_PROFILE, assume we're on the base identity.
	if m.profile == "" {
		m.profile = base.Profile
	}

	m.targets = m.awsService.GetSwitchTargets(m.profile, base)

	switch len(m.targets) {
	case 0:
		m.noRoles = true
		m.step = rsStepDone
		return func() tea.Msg { return rsQuitMsg{} }
	case 1:
		// Exactly one other identity: toggle straight to it without prompting.
		m.selected = m.targets[0]
		m.step = rsStepProcessing
		return tea.Batch(m.spinner.Tick, m.switchCmd(m.selected))
	default:
		rm := lists.NewRoleSwitchListModel(m.targets)
		m.roleModel = &rm
		m.step = rsStepSelect
		return nil
	}
}

func (m *RoleSwitchManager) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.roleModel != nil {
			contentWidth := m.width - 4
			if contentWidth < 20 {
				contentWidth = 20
			}
			contentHeight := m.height - 8
			if contentHeight < 10 {
				contentHeight = 10
			}
			m.roleModel.Update(tea.WindowSizeMsg{Width: contentWidth, Height: contentHeight})
		}
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			m.step = rsStepQuit
			return m, tea.Quit
		}
		if m.step == rsStepSelect && m.roleModel != nil {
			updated, cmd := m.roleModel.Update(msg)
			*m.roleModel = updated.(lists.RoleListModel)
			if m.roleModel.IsSelected() {
				m.selected = m.roleModel.GetSwitchTarget()
				m.step = rsStepProcessing
				return m, tea.Batch(m.spinner.Tick, m.switchCmd(m.selected))
			}
			return m, cmd
		}
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case rsDoneMsg:
		m.success = bool(msg)
		m.step = rsStepDone
		return m, func() tea.Msg { return rsQuitMsg{} }

	case rsErrMsg:
		m.err = msg
		m.step = rsStepDone
		return m, func() tea.Msg { return rsQuitMsg{} }

	case rsQuitMsg:
		return m, tea.Quit

	default:
		return m, nil
	}
}

func (m *RoleSwitchManager) View() string {
	switch m.step {
	case rsStepSelect:
		if m.roleModel == nil {
			return "Initializing role switch..."
		}
		return m.roleModel.View()
	case rsStepProcessing:
		content := fmt.Sprintf("%s %s",
			m.spinner.View(),
			lightGrayStyle.Render("switching role..."))
		return m.renderTitled("🔐 JJ AWS Role", content)
	default:
		return ""
	}
}

// switchCmd performs the identity switch (and optional ECR login) off-thread.
// An empty RoleArn means switch back to the base login; otherwise we assume the
// target role from the base session.
func (m *RoleSwitchManager) switchCmd(t core.SwitchTarget) tea.Cmd {
	return func() tea.Msg {
		if t.RoleArn == "" {
			profile, err := m.awsService.RestoreBaseSession()
			if err != nil {
				return rsErrMsg(err)
			}
			m.newProfile = profile
		} else {
			if _, err := m.awsService.AssumeRoleAsBase(t.Profile, t.RoleArn); err != nil {
				return rsErrMsg(err)
			}
			m.newProfile = t.Profile
		}

		// Always try ECR; if it's not available just skip it silently.
		if err := m.awsService.LoginToECR(); err == nil {
			m.ecrAuth = true
		}
		return rsDoneMsg(true)
	}
}

// FinalOutput returns the line printed after the TUI exits.
func (m *RoleSwitchManager) FinalOutput() string {
	var content string
	switch {
	case m.err != nil:
		content = fmt.Sprintf("%s %s",
			errorStyle.Render("✗"),
			lightGrayStyle.Render(m.err.Error()))
	case m.noRoles:
		content = lightGrayStyle.Render(
			fmt.Sprintf("No other roles to switch to from [%s]", m.profile))
	case m.success:
		content = fmt.Sprintf("%s - account [%s]",
			successStyle.Render("✓ Switched"),
			accentStyle.Render(m.newProfile))
		// ECR is best-effort; only surface it when it actually succeeded.
		if m.ecrAuth {
			content += fmt.Sprintf(" - ecr [%s]", accentStyle.Render("yes"))
		}
	default:
		content = lightGrayStyle.Render("No role selected")
	}

	return m.renderTitled("🔐 JJ AWS Role", content)
}

func (m *RoleSwitchManager) renderTitled(title, content string) string {
	vw := m.width
	if vw == 0 {
		vw = 80
	}

	titleStyle := lipgloss.NewStyle().MarginLeft(2).Padding(1, 2, 0, 2).Bold(true)
	styledTitle := titleStyle.Render(title)

	contentBox := lipgloss.NewStyle().
		Padding(0, 2).
		Width(min(vw-4, 80))
	styledContent := contentBox.Render(content)

	return lipgloss.JoinVertical(lipgloss.Left, styledTitle, "", styledContent)
}
