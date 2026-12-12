package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/podsni/ghox/internal/account"
	"github.com/podsni/ghox/internal/config"
)

// Table column widths
const (
	colWidthStatus   = 10
	colWidthName     = 15
	colWidthPlatform = 12
	colWidthIdentity = 30
	colWidthAuth     = 12
	colWidthHealth   = 10
)

// AccountTableRow represents a single row in the account table
type AccountTableRow struct {
	Status      string // Active indicator
	Name        string
	Platform    string // With icon
	GitIdentity string // name <email>
	AuthMethods string // SSH/Token indicators
	Health      string // Health status
}

// Table styles
var (
	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(AccentColor).
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(MutedColor)

	activeRowStyle = lipgloss.NewStyle().
			Foreground(SuccessColor).
			Bold(true)

	normalRowStyle = lipgloss.NewStyle().
			Foreground(TextColor)

	cellStyle = lipgloss.NewStyle().
			PaddingRight(2)
)

// RenderAccountTable renders accounts in a formatted table
func RenderAccountTable(accounts []config.Account, activeAccount string, healthStatuses map[string]*config.HealthStatus) string {
	if len(accounts) == 0 {
		return RenderEmptyAccountList()
	}

	var sb strings.Builder

	rows := make([]AccountTableRow, len(accounts))
	active := make([]bool, len(accounts))
	for i, acc := range accounts {
		active[i] = strings.EqualFold(acc.Name, activeAccount)

		// Get health status
		var healthStatus *config.HealthStatus
		if healthStatuses != nil {
			healthStatus = healthStatuses[acc.Name]
		}
		rows[i] = buildAccountRow(acc, active[i], healthStatus)
	}

	// Columns grow to fit their widest cell (e.g. a long self-hosted domain)
	widths := tableWidths{
		colWidthStatus, colWidthName, colWidthPlatform, colWidthIdentity, colWidthAuth, colWidthHealth,
	}
	for _, r := range rows {
		for c, cell := range []string{r.Status, r.Name, r.Platform, r.GitIdentity, r.AuthMethods, r.Health} {
			if c == 3 {
				continue // identity is truncated instead
			}
			if w := visibleLength(cell) + 2; w > widths[c] {
				widths[c] = w
			}
		}
	}

	sb.WriteString(renderTableHeaderWidths(widths))
	sb.WriteString("\n")
	for i, r := range rows {
		sb.WriteString(renderTableRowWidths(r, active[i], widths))
		sb.WriteString("\n")
	}

	return sb.String()
}

// tableWidths holds the width of each column (status, name, platform, identity, auth, health)
type tableWidths [6]int

var defaultTableWidths = tableWidths{
	colWidthStatus, colWidthName, colWidthPlatform, colWidthIdentity, colWidthAuth, colWidthHealth,
}

// RenderEmptyAccountList returns message for empty account list
func RenderEmptyAccountList() string {
	return WarningStyle.Render("No accounts configured") + "\n" +
		AccentStyle.Render("ℹ ") + TextStyle.Render("Run 'ghox add' to add your first account")
}

// buildAccountRow creates a table row from account data
func buildAccountRow(acc config.Account, isActive bool, healthStatus *config.HealthStatus) AccountTableRow {
	row := AccountTableRow{}

	// Status
	if isActive {
		row.Status = SuccessStyle.Render("✓ ACTIVE")
	} else {
		row.Status = MutedStyle.Render("○")
	}

	// Name
	row.Name = acc.Name

	// Platform with icon
	platformType := "github"
	customDomain := ""
	if acc.Platform != nil {
		platformType = acc.Platform.Type
		customDomain = acc.Platform.Domain
	}
	row.Platform = account.GetPlatformDisplay(platformType, customDomain)

	// Git Identity
	if acc.GitUserName != "" || acc.GitEmail != "" {
		if acc.GitUserName != "" && acc.GitEmail != "" {
			row.GitIdentity = fmt.Sprintf("%s <%s>", acc.GitUserName, acc.GitEmail)
		} else if acc.GitUserName != "" {
			row.GitIdentity = acc.GitUserName
		} else {
			row.GitIdentity = acc.GitEmail
		}
	} else {
		row.GitIdentity = MutedStyle.Render("-")
	}

	// Auth Methods
	authMethods := []string{}
	if acc.SSH != nil {
		authMethods = append(authMethods, "🔑SSH")
	}
	if acc.Token != nil {
		authMethods = append(authMethods, "🔐Token")
	}
	if len(authMethods) > 0 {
		row.AuthMethods = strings.Join(authMethods, " ")
	} else {
		row.AuthMethods = MutedStyle.Render("-")
	}

	// Health
	health := account.GetAccountHealth(acc, healthStatus)
	row.Health = account.FormatHealthDisplay(health)

	return row
}

// renderTableHeader renders the table header
func renderTableHeader() string {
	return renderTableHeaderWidths(defaultTableWidths)
}

func renderTableHeaderWidths(w tableWidths) string {
	headers := []string{
		padRight("STATUS", w[0]),
		padRight("NAME", w[1]),
		padRight("PLATFORM", w[2]),
		padRight("GIT IDENTITY", w[3]),
		padRight("AUTH", w[4]),
		padRight("HEALTH", w[5]),
	}

	headerLine := strings.Join(headers, "")
	return headerStyle.Render(headerLine)
}

// renderTableRow renders a single table row
func renderTableRow(row AccountTableRow, isActive bool) string {
	return renderTableRowWidths(row, isActive, defaultTableWidths)
}

func renderTableRowWidths(row AccountTableRow, isActive bool, w tableWidths) string {
	cells := []string{
		padRight(row.Status, w[0]),
		padRight(row.Name, w[1]),
		padRight(row.Platform, w[2]),
		padRight(truncate(row.GitIdentity, w[3]-2), w[3]),
		padRight(row.AuthMethods, w[4]),
		padRight(row.Health, w[5]),
	}

	rowLine := strings.Join(cells, "")

	if isActive {
		return activeRowStyle.Render(rowLine)
	}
	return normalRowStyle.Render(rowLine)
}

// padRight pads a string to the right with spaces
func padRight(s string, width int) string {
	// Calculate visible length (excluding ANSI codes)
	visibleLen := visibleLength(s)
	if visibleLen >= width {
		return s
	}
	return s + strings.Repeat(" ", width-visibleLen)
}

// truncate truncates a string to max length with ellipsis
func truncate(s string, maxLen int) string {
	if visibleLength(s) <= maxLen {
		return s
	}
	// Simple truncation - doesn't handle ANSI codes perfectly
	runes := []rune(s)
	if len(runes) > maxLen-3 {
		return string(runes[:maxLen-3]) + "..."
	}
	return s
}

// visibleLength returns the visible length of a string (excluding ANSI codes)
// (terminal cells: emoji and other wide characters count as two)
func visibleLength(s string) int {
	return lipgloss.Width(s)
}

// RenderAccountSummary renders a summary line for accounts
func RenderAccountSummary(total int, activeAccount string) string {
	summary := fmt.Sprintf("Total accounts: %d", total)
	if activeAccount != "" {
		summary += fmt.Sprintf(" | Active: %s", SuccessStyle.Render(activeAccount))
	}
	return AccentStyle.Render("ℹ ") + TextStyle.Render(summary)
}
