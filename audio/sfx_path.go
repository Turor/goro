package audio

import (
	"path/filepath"
	"strings"
)

func normalizeSFXPath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, "\"")
	path = strings.ReplaceAll(path, "/", "\\")
	path = strings.TrimPrefix(path, ".\\")
	path = strings.TrimPrefix(path, "data\\")
	if path == "" {
		return ""
	}
	if filepath.Ext(path) == "" {
		path += ".wav"
	}
	return path
}

func SFXKey(path string) string {
	return sfxFileKey(path)
}

func sfxFileKey(path string) string {
	path = strings.ToLower(normalizeSFXPath(path))
	if strings.HasPrefix(path, "wav\\") {
		return path[len("wav\\"):]
	}
	return path
}
