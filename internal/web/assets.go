package web

import "embed"

// Assets contains the UI so the application can be started from any working directory.
//
//go:embed assets/*
var Assets embed.FS
