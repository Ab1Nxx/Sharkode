//go:build !windows

package main

import "os"

func platformDesktop() desktop { return nil }

func readProfile() (*profile, error) { return nil, nil }
func deleteProfile() error           { return nil }
func saveProfile(profile) error      { return nil }

func runWakePolicy(ch <-chan string) {
	for range ch {
	}
}

func prepareDesktopWindow() (func(), error) { return nil, nil }
func runDesktopWindow(string) error         { return nil }
func showStartupError(error)                {}

func packagedForUpdates() bool { return false }

func autoStartEnabled() bool                                          { return false }
func setAutoStart(bool) error                                         { return os.ErrInvalid }
func openCurtain(key string, stop <-chan struct{}, exit func()) error { return os.ErrInvalid }

const stagingPrefix = ".sharkode-update-"

func startUpdate(string, []byte, string) error { return os.ErrInvalid }
func applyStagedUpdate() error                 { return os.ErrInvalid }
