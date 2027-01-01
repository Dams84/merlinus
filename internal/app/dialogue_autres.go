//go:build !windows

package app

// surveillerOuvertureDialogue : mesure propre a Windows (dialogue_windows.go).
func surveillerOuvertureDialogue() (fin func()) { return func() {} }
