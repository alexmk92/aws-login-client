package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/log"

	"github.com/alexmk92/aws-login/core"
	"github.com/alexmk92/aws-login/core/auth_drivers"
	"github.com/alexmk92/aws-login/ui"
)

// It's nice to keep the main file as lean as possible, use this to set up things like
// logging, singleton invocations, environment variables, etc.
func main() {
	// Set up logger with JJ branding
	log.SetReportTimestamp(false)
	log.SetPrefix("j&j-aws-login")

	// Parse args. We support a dedicated "switch-role" command for the aws-role
	// flow, while preserving the legacy behaviour where any other argument
	// (e.g. attempt-ecr-login) signals that we should try to log in to ECR.
	switchRole := false
	restoreSession := false
	attemptECRLogin := false
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--switch-role", "switch-role":
			switchRole = true
		case "--restore-session", "restore-session":
			restoreSession = true
		default:
			attemptECRLogin = true
		}
	}

	// Switching role always attempts an ECR login (it's a no-op / silent skip if
	// ECR isn't reachable), so the flag is irrelevant in that flow.
	if switchRole {
		attemptECRLogin = true
	}

	// Create the core AWS service to be consumed by the UI manager
	awsService := core.NewAWSService(attemptECRLogin)

	// Non-interactive resume for new terminal tabs: restore the last-active
	// session (falling back to the base login) and write it to /tmp for the
	// shell hook to source. No MFA, no UI - and on failure we exit quietly
	// (non-zero, no output) so a fresh shell without a session stays silent.
	if restoreSession {
		if _, err := awsService.RestoreActiveSession(); err != nil {
			os.Exit(1)
		}
		return
	}

	// The aws-role flow reuses the credentials of the session you're already
	// logged into to assume a different role, so it needs no auth driver.
	if switchRole {
		manager := ui.StartRoleSwitch(awsService)
		p := tea.NewProgram(manager)
		if _, err := p.Run(); err != nil {
			log.Fatal("Error switching AWS role", "error", err)
		}
		if out := manager.FinalOutput(); out != "" {
			fmt.Println(out)
		}
		return
	}

	// Default to unknown driver, this means the UI layer will prompt the user to select a driver
	// unless the AWS_LOGIN_AUTH_DRIVER environment variable is set, at which point it will be
	var authDriverName auth_drivers.AuthDriverName = auth_drivers.AuthDriverUnknown

	// Just demonstrating how you can assign a variable AND assert on it immediately
	// inside of an if statement
	if driverStr := os.Getenv("AWS_LOGIN_AUTH_DRIVER"); driverStr != "" {
		// Again with our inline assertion so we can assign the driver with the safely parsed type
		if driver, err := auth_drivers.ParseAuthDriver(driverStr); err == nil {
			authDriverName = driver
		}
	}

	// Create the UI manager for tea to consume: https://github.com/charmbracelet/bubbletea
	uiManager := ui.Start(awsService, authDriverName)
	// Now, delegate tea to utilize our uiManager
	p := tea.NewProgram(uiManager)
	if _, err := p.Run(); err != nil {
		log.Fatal("Error AWS login", "error", err)
	}

	// After program exits, print the final output so it persists
	if out := uiManager.FinalOutput(); out != "" {
		// Ensure we end with a newline for shell friendliness
		// Im only doing this until I read the bubb;etea docs
		// properly and can figur out why it wont print my final msg
		fmt.Println(out)
	}
}
