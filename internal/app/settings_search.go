package app

import (
	"github.com/11ximi/lite-ui/components"
	"github.com/11ximi/lite-ui/settingsui"
	"github.com/11ximi/lite-ui/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-clip/internal/i18n"
)

func clipSettingsPageTitle(page string) string {
	switch page {
	case "input":
		return i18n.T("Summon & paste")
	case "privacy":
		return i18n.T("History & privacy")
	case "general":
		return i18n.T("General")
	case "appearance":
		return i18n.T("Appearance")
	case "updates":
		return i18n.T("About & updates")
	default:
		return i18n.T("General")
	}
}

func clipSettingsSearchEntries() []settingsui.Entry {
	entry := func(key, page, section, title, desc, aliases string) settingsui.Entry {
		return settingsui.Entry{Key: key, Page: page, Section: section, Title: title, Desc: desc, Aliases: aliases}
	}
	return []settingsui.Entry{
		entry("hotkey", "input", i18n.T("Summon & window"), i18n.T("Global hotkey"), i18n.T("Click the recorder to set any shortcut (avoids hijacking Win+V)."), "shortcut hotkey paste 快捷键 唤出 粘贴"),
		entry("popup-position", "input", i18n.T("Summon & window"), i18n.T("Popup position"), i18n.T("Where the clipboard panel appears when summoned."), "panel position cursor center 面板 位置 鼠标 居中"),
		entry("click-action", "input", i18n.T("Paste & interaction"), i18n.T("Click item action"), i18n.T("Choose whether a single click pastes immediately or selects first."), "click paste select 单击 双击 粘贴"),
		entry("auto-paste", "input", i18n.T("Paste & interaction"), i18n.T("Auto-paste"), i18n.T("Hides the panel, restores focus, and pastes automatically."), "ctrl v paste focus 自动粘贴 自动发送"),
		entry("hide-blur", "input", i18n.T("Paste & interaction"), i18n.T("Hide when focus is lost"), i18n.T("Closes the panel automatically when you click outside."), "blur focus hide 失焦 隐藏"),
		entry("history-limit", "privacy", i18n.T("History & retention"), i18n.T("History limit"), i18n.T("Older unpinned items are trimmed automatically; pinned items stay forever."), "limit count trim 上限 条数 淘汰"),
		entry("auto-expire", "privacy", i18n.T("History & retention"), i18n.T("Auto-expire unpinned"), i18n.T("Automatically removes unpinned items older than this period."), "expire retention days 过期 保留 天数"),
		entry("ignore-secrets", "privacy", i18n.T("Privacy protection"), i18n.T("Ignore sensitive tokens"), i18n.T("Skips text looking like API keys or private key blocks (e.g. sk-…, PEM)."), "secret token api key privacy 敏感 密钥 隐私"),
		entry("ignore-noise", "privacy", i18n.T("Privacy protection"), i18n.T("Ignore border/separator selections"), i18n.T("Skips selections made only of border or divider characters (e.g. -----, ─────) and restores the previous clipboard item."), "separator noise border 分隔符 边框"),
		entry("ignored-apps", "privacy", i18n.T("Privacy protection"), i18n.T("Ignored apps"), i18n.T("Clipboard copies from these processes are never recorded (one per line)."), "exclude app process privacy 忽略 进程 应用"),
		entry("backup-pinned", "privacy", i18n.T("Backup & cleanup"), i18n.T("Backup pinned snippets"), i18n.T("Export or import pinned text snippets as local JSON."), "backup export import json 备份 导出 导入 固定"),
		entry("clear-unpinned", "privacy", i18n.T("Backup & cleanup"), i18n.T("Clear unpinned"), i18n.T("Removes all unpinned items while keeping pinned snippets intact."), "clear delete clean 清空 删除 清理"),
		entry("language", "general", i18n.T("Language & startup"), i18n.T("Language"), i18n.T("Interface language and Windows startup."), "english chinese language 中文 英文 界面语言"),
		entry("startup", "general", i18n.T("Language & startup"), i18n.T("Startup"), i18n.T("Interface language and Windows startup."), "launch login startup tray 开机 启动 自启 托盘"),
		entry("appearance-theme", "appearance", i18n.T("Theme & typography"), i18n.T("Theme & typography"), i18n.T("Theme & typography"), "theme dark light accent color font 主题 深色 浅色 强调色 字体"),
		entry("window-material", "appearance", i18n.T("Window material"), i18n.T("Window shell style"), i18n.T("Choose glass vibrancy, transparent tint, or solid opaque."), "glass transparent opaque material 玻璃 透明 不透明 材质"),
		entry("updates", "updates", i18n.T("Software updates"), i18n.T("Software updates"), i18n.T("About & local data"), "update upgrade version 更新 升级 版本"),
		entry("about-data", "updates", i18n.T("About & local data"), i18n.T("Data folder"), i18n.T("History, cached images, and settings are stored strictly on this device."), "folder data directory 数据目录 文件夹"),
		entry("about-home", "updates", i18n.T("About & local data"), i18n.T("Project homepage"), i18n.T("Release notes & source code on GitHub."), "github source release 主页 源码 发布"),
	}
}

func (a *App) viewSettingsFocusNotice(d tokens.Tokens) {
	focus := a.SettingsFocus.Peek()
	title := focus
	for _, e := range clipSettingsSearchEntries() {
		if e.Key == focus {
			title = e.Title
			break
		}
	}
	ui.Row().Key("settings-focus").Style(
		s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Align(s.Center), s.NoShrink(true),
		s.Radius(tokens.ControlRadius), s.Background(d.AccentSoft),
		s.BorderWidth(1), s.BorderColor(d.Accent.Alpha(0.22)),
	).Children(func() {
		ui.Text(i18n.Tf("Located: %s", title)).Style(
			s.FontSize(tokens.Scaled(tokens.MetaSize)), s.TextColor(d.Text), s.Grow(1),
		)
		components.ActionButton(d, components.ButtonSecondary, "settings-focus-clear", i18n.T("Clear search"), "close").
			OnClick(func() { a.SettingsFocus.Set("") })
	})
}
