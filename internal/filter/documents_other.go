//go:build !windows && !linux

package filter

func knownDocumentsDir() string { return "" }

func extraDocumentsDirs() []string { return nil }
