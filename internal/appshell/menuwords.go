package appshell

import (
	"errors"
	"net/url"
	"strings"

	"github.com/chenhg5/linker/internal/i18n"
)

// HelpURL is the page the Help menu opens in the browser.
const HelpURL = "https://github.com/chenhg5/linker#readme"

// HelpTitle is the menu bar's Help menu.
func HelpTitle(l i18n.Lang) string {
	return i18n.Pick(l, "Help", "帮助", "輔助說明", "Справка")
}

// HelpItem is its one item, opening HelpURL.
func HelpItem(l i18n.Lang, app string) string {
	return i18n.Pick(l, app+" Help", app+" 帮助", app+" 輔助說明", "Справка "+app)
}

// menuWords are the Chinese and Russian texts of the macOS menu bar's standard menus,
// by the English label Wails gives them, in the words macOS itself uses.
var menuWords = map[string][3]string{
	"File":                  {"文件", "檔案", "Файл"},
	"Edit":                  {"编辑", "編輯", "Правка"},
	"View":                  {"显示", "顯示方式", "Вид"},
	"Window":                {"窗口", "視窗", "Окно"},
	"Services":              {"服务", "服務", "Службы"},
	"Hide Others":           {"隐藏其他", "隱藏其他", "Скрыть остальные"},
	"Show All":              {"全部显示", "顯示全部", "Показать все"},
	"Close":                 {"关闭", "關閉", "Закрыть"},
	"Undo":                  {"撤销", "還原", "Отменить"},
	"Redo":                  {"重做", "重做", "Повторить"},
	"Cut":                   {"剪切", "剪下", "Вырезать"},
	"Copy":                  {"拷贝", "拷貝", "Скопировать"},
	"Paste":                 {"粘贴", "貼上", "Вставить"},
	"Paste and Match Style": {"粘贴并匹配样式", "貼上並符合樣式", "Вставить и согласовать стиль"},
	"Delete":                {"删除", "刪除", "Удалить"},
	"Select All":            {"全选", "全選", "Выбрать все"},
	"Speech":                {"语音", "語音", "Речь"},
	"Start Speaking":        {"开始朗读", "開始朗讀", "Начать проговаривание"},
	"Stop Speaking":         {"停止朗读", "停止朗讀", "Остановить проговаривание"},
	"Reload":                {"重新载入", "重新載入", "Перезагрузить"},
	"Force Reload":          {"强制重新载入", "強制重新載入", "Перезагрузить принудительно"},
	"Actual Size":           {"实际大小", "實際大小", "Фактический размер"},
	"Zoom In":               {"放大", "放大", "Увеличить"},
	"Zoom Out":              {"缩小", "縮小", "Уменьшить"},
	"Toggle Full Screen":    {"切换全屏幕", "切換全螢幕", "Включить или выключить полноэкранный режим"},
	"Minimize":              {"最小化", "縮到最小", "Свернуть"},
	"Zoom":                  {"缩放", "縮放", "Изменить масштаб"},
	"Bring All to Front":    {"前置全部窗口", "將此程式所有視窗移至最前", "Все окна — на передний план"},
}

// menuAppWords are those followed by the app's name ("Quit Linker").
var menuAppWords = map[string][3]string{
	"About": {"关于", "關於", "О приложении"},
	"Hide":  {"隐藏", "隱藏", "Скрыть"},
	"Quit":  {"退出", "結束", "Завершить"},
}

// MenuLabel is a standard menu label in l. One it does not know (the app
// menu's own name, a new Wails item) stays as it is.
func MenuLabel(l i18n.Lang, label, app string) string {
	if w, ok := menuWords[label]; ok {
		return i18n.Pick(l, label, w[0], w[1], w[2])
	}
	if verb, ok := strings.CutSuffix(label, " "+app); ok {
		if w, ok := menuAppWords[verb]; ok {
			return i18n.Pick(l, label, w[0]+" "+app, w[1]+" "+app, w[2]+" "+app)
		}
	}
	return label
}

// WebURL checks an address the UI asks to open in the browser: only web
// pages, never a file or another app's link.
func WebURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", errors.New("not a web address")
	}
	if (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return "", errors.New("only http and https addresses open in the browser")
	}
	return u.String(), nil
}
