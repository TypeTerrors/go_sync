//go:build desktop && linux

package ui

import "github.com/ncruces/zenity"

func (a *App) openWindow(action string) error {
	return a.presentation.dashboard.openWindow(action)
}

func (a *App) nativeQuestion(string, string) (bool, error) { return false, nil }
func (a *App) showMessage(title, message string, failure bool) error {
	if failure {
		return zenity.Error(message, a.options(title)...)
	}
	return zenity.Info(message, a.options(title)...)
}
