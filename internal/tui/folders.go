package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

func expandPath(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			path = home
		} else {
			path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
	}
	if path == "" {
		return "", fmt.Errorf("choose a folder")
	}
	return filepath.Abs(path)
}
func readDirectory(path string, create bool) tea.Cmd {
	return func() tea.Msg {
		path, err := expandPath(path)
		if err != nil {
			return directoryMsg{err: err}
		}
		if create {
			if err = os.MkdirAll(path, 0755); err != nil {
				return directoryMsg{err: err}
			}
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return directoryMsg{err: err}
		}
		items := []list.Item{row{id: path, title: "Use this folder", description: path}}
		if parent := filepath.Dir(path); parent != path {
			items = append(items, row{id: parent, title: "..", description: "Parent folder"})
		}
		for _, e := range entries {
			if e.IsDir() {
				items = append(items, row{id: filepath.Join(path, e.Name()), title: e.Name() + string(os.PathSeparator), description: "Folder"})
			}
		}
		return directoryMsg{path: path, items: items}
	}
}
func chooseDirectory(path string) tea.Cmd {
	return func() tea.Msg {
		path, err := expandPath(path)
		if err == nil {
			var info os.FileInfo
			info, err = os.Stat(path)
			if err == nil && !info.IsDir() {
				err = fmt.Errorf("choose a folder, not a file")
			}
		}
		return chosenFolderMsg{path, err}
	}
}
