package main

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const startupKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const startupName = "Sharkode Host"

func autoStartEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, startupKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	command, _, err := key.GetStringValue(startupName)
	exe, pathErr := os.Executable()
	return err == nil && pathErr == nil && strings.EqualFold(command, `"`+exe+`"`)
}

func setAutoStart(enabled bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, startupKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if enabled {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return key.SetStringValue(startupName, `"`+exe+`"`)
	}
	err = key.DeleteValue(startupName)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
