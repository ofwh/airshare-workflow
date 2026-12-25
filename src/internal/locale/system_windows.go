package locale

import "golang.org/x/sys/windows"

func systemChinese() bool {
	language, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	return language&0x3ff == 0x04
}
