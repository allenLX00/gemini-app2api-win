package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type appearanceSettings struct {
	Theme string `json:"theme"`
}

var themeModes = []string{"system", "light", "dark"}

func defaultAppearance() appearanceSettings { return appearanceSettings{Theme: "system"} }
func (s appearanceSettings) valid() bool {
	for _, m := range themeModes {
		if m == s.Theme {
			return true
		}
	}
	return false
}
func (s appearanceSettings) dark(systemDark bool) bool {
	return s.Theme == "dark" || (s.Theme != "light" && systemDark)
}
func appearancePath(data string) string { return filepath.Join(filepath.Dir(data), "appearance.json") }
func loadAppearance(data string) (appearanceSettings, error) {
	b, e := os.ReadFile(appearancePath(data))
	if os.IsNotExist(e) {
		return defaultAppearance(), nil
	}
	if e != nil {
		return defaultAppearance(), e
	}
	var s appearanceSettings
	if len(b) > 4096 || json.Unmarshal(b, &s) != nil || !s.valid() {
		return defaultAppearance(), errors.New("外观配置无效")
	}
	return s, nil
}
func saveAppearance(data string, s appearanceSettings) error {
	if !s.valid() {
		return errors.New("未知主题")
	}
	b, e := json.MarshalIndent(s, "", "  ")
	if e != nil {
		return e
	}
	return atomicWrite(appearancePath(data), b)
}
