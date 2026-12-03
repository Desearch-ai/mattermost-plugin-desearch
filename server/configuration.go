package main

import (
	"io"
	"os"
	"slices"
	"strings"
	"unicode"
)

const (
	mountedFile = "/run/secrets/desearch_api_key"
	maxKeyBytes = 512
)

type configuration struct {
	AllowedChannelIDs string
}

func (c configuration) allows(channelID string) bool {
	ids := strings.FieldsFunc(c.AllowedChannelIDs, func(r rune) bool {
		return r == ',' || unicode.IsSpace(r)
	})
	return slices.Contains(ids, channelID)
}

// Read per search so an administrator can atomically rotate or remove the mounted secret.
func readCredential() string {
	info, err := os.Stat(mountedFile)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	file, err := os.Open(mountedFile)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()

	raw, err := io.ReadAll(io.LimitReader(file, maxKeyBytes+1))
	key := strings.TrimSpace(string(raw))
	if err != nil || len(raw) > maxKeyBytes || key == "" || strings.IndexFunc(key, func(r rune) bool {
		return r < '!' || r > '~'
	}) >= 0 {
		return ""
	}
	return key
}
