//go:build darwin

package main

// On the Mac the menu bar icon is the app itself (app/mac/tray.swift), which starts this program.
func startTray(url string) {}
func stopTray()            {}
