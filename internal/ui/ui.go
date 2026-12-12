package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"
)

// ASCII art title for GHOX
const asciiTitle = `
 ██████╗ ██╗  ██╗ ██████╗ ██╗  ██╗
██╔════╝ ██║  ██║██╔═══██╗╚██╗██╔╝
██║  ███╗███████║██║   ██║ ╚███╔╝ 
██║   ██║██╔══██║██║   ██║ ██╔██╗ 
╚██████╔╝██║  ██║╚██████╔╝██╔╝ ██╗
 ╚═════╝ ╚═╝  ╚═╝ ╚═════╝ ╚═╝  ╚═╝`

// ShowTitle displays the application title
func ShowTitle() {
	// Apply gradient-like effect using primary and secondary colors
	lines := strings.Split(asciiTitle, "\n")
	for i, line := range lines {
		if i < len(lines)/2 {
			fmt.Println(PrimaryStyle.Render(line))
		} else {
			fmt.Println(SecondaryStyle.Render(line))
		}
	}
	fmt.Println(MutedStyle.Render("✨ GitHub Account Switcher & Universal Downloader ✨"))
	fmt.Println()
}

// BoxOptions configures box display
type BoxOptions struct {
	Title   string
	Type    string // "info", "success", "warning", "error"
	Padding int
}

// ShowBox displays content in a styled box
func ShowBox(content string, opts BoxOptions) {
	var style lipgloss.Style

	switch opts.Type {
	case "success":
		style = SuccessBoxStyle
	case "warning":
		style = WarningBoxStyle
	case "error":
		style = ErrorBoxStyle
	default:
		style = BoxStyle
	}

	if opts.Title != "" {
		titleStyle := lipgloss.NewStyle().Bold(true)
		switch opts.Type {
		case "success":
			titleStyle = titleStyle.Foreground(SuccessColor)
		case "warning":
			titleStyle = titleStyle.Foreground(WarningColor)
		case "error":
			titleStyle = titleStyle.Foreground(ErrorColor)
		default:
			titleStyle = titleStyle.Foreground(PrimaryColor)
		}
		fmt.Println(titleStyle.Render("┌─ " + opts.Title + " ─┐"))
	}

	fmt.Println(style.Render(content))
	fmt.Println()
}

// ShowSuccess displays a success message
func ShowSuccess(message string) {
	fmt.Println(SuccessStyle.Render("✓ ") + TextStyle.Render(message))
}

// ShowError displays an error message
func ShowError(message string) {
	fmt.Println(ErrorStyle.Render("✗ ") + TextStyle.Render(message))
}

// ShowWarning displays a warning message
func ShowWarning(message string) {
	fmt.Println(WarningStyle.Render("⚠ ") + TextStyle.Render(message))
}

// ShowInfo displays an info message
func ShowInfo(message string) {
	fmt.Println(AccentStyle.Render("ℹ ") + TextStyle.Render(message))
}

// ShowSection displays a section header
func ShowSection(title string) {
	fmt.Println()
	fmt.Println(SectionStyle.Render("▶ " + title))
	fmt.Println(MutedStyle.Render(strings.Repeat("─", 50)))
	fmt.Println()
}

// ShowSeparator displays a separator line
func ShowSeparator() {
	fmt.Println(MutedStyle.Render(strings.Repeat("─", 60)))
}

// ShowList displays a list of items
func ShowList(items []string) {
	for i, item := range items {
		bullet := AccentStyle.Render("●")
		index := DimStyle.Render(fmt.Sprintf("[%d]", i+1))
		fmt.Printf("  %s %s %s\n", bullet, index, TextStyle.Render(item))
	}
	fmt.Println()
}

// ShowKeyValue displays a key-value pair
func ShowKeyValue(key, value string) {
	fmt.Printf("%s: %s\n", AccentStyle.Render(key), TextStyle.Render(value))
}

// ShowIndentedKeyValue displays an indented key-value pair
func ShowIndentedKeyValue(key, value string, indent int) {
	prefix := strings.Repeat("  ", indent)
	fmt.Printf("%s%s: %s\n", prefix, MutedStyle.Render(key), TextStyle.Render(value))
}

// stdin is shared by all prompts so that buffered input (for example when
// answers are piped in) is never lost between two prompts.
var stdin = bufio.NewReader(os.Stdin)

// readLine reads a full line from stdin (spaces are kept) without the line ending.
// At EOF it returns whatever was read, possibly an empty string.
func readLine() string {
	line, _ := stdin.ReadString('\n')
	return strings.TrimSpace(line)
}

// Confirm prompts for yes/no confirmation
func Confirm(message string) bool {
	fmt.Printf("%s %s [y/N]: ", PrimaryStyle.Render("◉"), TextStyle.Render(message))
	response := strings.ToLower(readLine())
	return response == "y" || response == "yes"
}

// Prompt prompts for text input. The whole line is returned, so values with
// spaces (for example a git user.name like "Jane Doe") work.
func Prompt(message string) string {
	fmt.Printf("%s %s: ", PrimaryStyle.Render("◇"), TextStyle.Render(message))
	return readLine()
}

// PromptWithDefault prompts for text input with a default value
func PromptWithDefault(message, defaultValue string) string {
	if defaultValue != "" {
		fmt.Printf("%s %s [%s]: ", PrimaryStyle.Render("◇"), TextStyle.Render(message), DimStyle.Render(defaultValue))
	} else {
		fmt.Printf("%s %s: ", PrimaryStyle.Render("◇"), TextStyle.Render(message))
	}
	response := readLine()
	if response == "" {
		return defaultValue
	}
	return response
}

// PromptPassword prompts for secret input. When stdin is a terminal the input
// is not echoed.
func PromptPassword(message string) string {
	fmt.Printf("%s %s: ", PrimaryStyle.Render("◇"), TextStyle.Render(message))
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		secret, err := term.ReadPassword(fd)
		fmt.Println()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(secret))
	}
	return readLine()
}
