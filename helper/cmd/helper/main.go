package main

import (
	"os"
	"path/filepath"

	"phylactory/internal/helper"
	"phylactory/internal/winx"
)

// Version is set when the program is built.
var Version = "dev"

// Repo is where new versions are published (GitHub releases tagged helper-vX.Y.Z with PhylactoryHelper-Setup.exe attached).
const Repo = "Sad-Csharp/MTG-Officiated"

func appRoot() string {
	if r := os.Getenv("PH_ROOT"); r != "" {
		return r
	}
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func newServer(quit func()) *helper.Server {
	s := &helper.Server{Root: appRoot(), Version: Version, Site: os.Getenv("PH_SITE"), OnQuit: quit}
	s.AI = &helper.AI{ServerExe: os.Getenv("PH_LLAMA_SERVER"), ModelPath: os.Getenv("PH_MODEL")}
	s.Init()
	s.Updater = &helper.Updater{Repo: Repo, Current: Version, Root: s.Root, Launch: launchSetup, Idle: s.Idle,
		Log: func(kind, text string) { s.Logf("%s", text) }}
	return s
}

// launchSetup runs a downloaded installer with no questions and no message at the end; it closes this program,
// updates it and starts it again.
func launchSetup(p string) error { return winx.Detach(p, "--silent") }
