//go:build windows

package main

var appearance = defaultAppearance()
var themeLabels = []string{"跟随系统", "浅色模式", "深色模式"}

func themeIndex() int {
	for i, m := range themeModes {
		if m == appearance.Theme {
			return i
		}
	}
	return 0
}
func themeButtonText() string { return "外观：" + themeLabels[themeIndex()] + "  ▾" }
func setAppearance(s appearanceSettings) error {
	if e := saveAppearance(data, s); e != nil {
		return e
	}
	appearance = s
	text(buttons[idTheme], themeButtonText())
	updateTheme()
	return nil
}
func appearanceMenu() {
	n := chooseMenu(buttons[idTheme], themeLabels, themeIndex())
	if n < 0 || closing || n == themeIndex() {
		return
	}
	if e := setAppearance(appearanceSettings{Theme: themeModes[n]}); e != nil {
		message("保存外观设置失败：" + e.Error())
	}
}
