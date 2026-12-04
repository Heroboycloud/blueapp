package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	left, err := os.Getwd()
	if err != nil {
		left = "."
	}
	right, err := os.UserHomeDir()
	if err != nil || right == "" {
		right = left
	}
	if len(os.Args) > 1 {
		left = os.Args[1]
	}
	if len(os.Args) > 2 {
		right = os.Args[2]
	}
	left, right = absDir(left), absDir(right)

	p := tea.NewProgram(newModel(left, right), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
}
