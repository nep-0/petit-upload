package main

import (
	"errors"
	"fmt"
	"strings"
)

type uiLanguage string

const (
	english           uiLanguage = "en"
	simplifiedChinese uiLanguage = "zh-Hans"
)

func defaultLanguage(preferred []string) uiLanguage {
	if len(preferred) > 0 {
		base, _, _ := strings.Cut(strings.ToLower(preferred[0]), "-")
		switch base {
		case "zh", "yue", "cmn":
			return simplifiedChinese
		}
	}
	return english
}

func (l uiLanguage) text(message string) string {
	if l == simplifiedChinese {
		if translated, ok := chineseText[message]; ok {
			return translated
		}
	}
	return message
}

func (l uiLanguage) format(message string, args ...any) string {
	return fmt.Sprintf(l.text(message), args...)
}

// userError retains the message key until the UI renders the error. CLI
// output stays in English, and system and server details remain intact.
type userError struct {
	message string
	args    []any
}

func problem(message string, args ...any) *userError { return &userError{message, args} }
func (e *userError) Error() string                   { return e.localized(english) }
func (e *userError) localized(l uiLanguage) string {
	return fmt.Errorf(l.text(e.message), e.args...).Error()
}
func (e *userError) Unwrap() error { return errors.Unwrap(fmt.Errorf(e.message, e.args...)) }

func (l uiLanguage) errorText(err error) string {
	switch e := err.(type) {
	case *userError:
		return e.localized(l)
	case shopStatus:
		return l.format("shop returned HTTP %d", e)
	case interface{ Unwrap() []error }:
		var lines []string
		for _, child := range e.Unwrap() {
			lines = append(lines, l.errorText(child))
		}
		return strings.Join(lines, "\n")
	default:
		return err.Error()
	}
}

var chineseText = map[string]string{
	"Browse":                                "浏览",
	"Contribute":                            "投稿",
	"Players":                               "玩家",
	"System language":                       "跟随系统",
	"App language":                          "应用语言",
	"Today at Glenn’s Goods":                "今日格连商店",
	"Search listings":                       "搜索商品",
	"Item name, nickname, UID or Star Code": "商品名、昵称、UID 或星球码",
	"Search":                                "搜索",
	"Open site":                             "打开网站",
	"Search the community shop. Listings reset at 06:00 UTC+8.": "搜索玩家分享的商品。列表每天北京时间 06:00 重置。",
	"No matching listings today.":                               "今天没有符合条件的商品。",
	"Copy UID":                                                  "复制 UID",
	"UID copied.":                                               "已复制 UID。",
	"Copy Star Code":                                            "复制星球码",
	"Star Code copied.":                                         "已复制星球码。",
	"Save player":                                               "保存玩家",
	"Load more":                                                 "加载更多",
	"Saved players":                                             "已保存的玩家",
	"These identities stay on this PC until you choose to publish or copy them.": "玩家资料仅保存在本机，除非你主动发布或复制。",
	"Edit":             "编辑",
	"Use as owner":     "设为店主",
	"Add a player":     "添加玩家",
	"Edit player":      "编辑玩家",
	"Nickname":         "昵称",
	"Star Code":        "星球码",
	"My planet":        "我的星球",
	"My planet · %s":   "我的星球 · %s",
	"Cancel edit":      "取消编辑",
	"Remove player":    "删除玩家",
	"Ready to capture": "可以截图",
	"This player is already saved. Select Edit to change the entry.":      "该玩家已保存。如需修改，请点「编辑」。",
	"Finish or clear this player’s draft before changing their identity.": "请先发布或清空该玩家的草稿，再修改其身份信息。",
	"Saved %s.": "已保存 %s。",
	"Finish or clear this player’s draft before removing them.": "请先发布或清空该玩家的草稿，再删除该玩家。",
	"Remove player?":      "删除该玩家？",
	"Remove":              "删除",
	"Player removed.":     "已删除玩家。",
	"Cancel":              "取消",
	"Review a shop draft": "审核商店草稿",
	"Choose the shop owner before capturing. The game HUD UID is never used as the owner.": "截图前请先选择店主。应用不会将游戏画面中的 UID 自动设为店主。",
	"Manage players":   "管理玩家",
	"Capture shortcut": "截图快捷键",
	"Save shortcut":    "保存快捷键",
	"Reset shortcut":   "重置快捷键",
	"%s. Use the overlay button or choose a different shortcut.": "%s。请使用悬浮窗按钮，或更换快捷键。",
	"Show capture overlay": "显示截图悬浮窗",
	"Move overlay right":   "将悬浮窗移到右侧",
	"Move overlay left":    "将悬浮窗移到左侧",
	"Select a saved player or add your own planet in Players.": "请选择已保存的玩家，或在「玩家」中添加自己的星球。",
	"Shop owner: %s · %s":         "店主：%s · %s",
	"Import screenshots":          "导入截图",
	"Paste image":                 "粘贴图片",
	"Add item manually":           "手动添加商品",
	"No items in this draft yet.": "草稿中还没有商品。",
	"This draft predates the shop reset. Check availability before posting.": "这份草稿早于本次商店重置。发布前请确认商品仍在售。",
	"Item %d":          "商品 %d",
	"Enter item name":  "输入商品名",
	"Check name":       "请核对名称",
	"Publish to site…": "发布到网站…",
	"Copy item names":  "复制商品名",
	"Item names copied. Paste them into the first item field on the shop site.": "已复制商品名，可粘贴到网站的第一个商品输入框。",
	"Copy owner UID":               "复制店主 UID",
	"Shop owner UID copied.":       "已复制店主 UID。",
	"Open shop site":               "打开商店网站",
	"Clear draft…":                 "清空草稿…",
	"Clear this shop draft?":       "清空这家商店的草稿？",
	"Clear":                        "清空",
	"Select a shop owner":          "请选择店主",
	"Shortcut unavailable":         "快捷键不可用",
	"Capture":                      "截图",
	"Petit Upload · Glenn’s Goods": "Petit Upload · 格连商店",
	"%s unavailable: %v":           "无法使用 %s：%v",
	"The shop day reset. Search to load today’s listings.":               "商店列表已重置，请搜索以加载今日商品。",
	"Enter a shortcut with a modifier, such as Ctrl+Shift+F10.":          "请输入带修饰键的快捷键，例如 Ctrl+Shift+F10。",
	"Capture shortcut is already set to %s.":                             "截图快捷键已是 %s。",
	"Could not use %s: %v":                                               "无法使用 %s：%v",
	"Capture shortcut set to %s.":                                        "截图快捷键已设为 %s。",
	"Could not save local data: %v":                                      "无法保存本地数据：%v",
	"Select the shop owner in Petit Upload.":                             "请在 Petit Upload 中选择店主。",
	"No frame exported: capture failed before OCR.":                      "未导出画面：截图失败，尚未进行文字识别。",
	"Could not save %s: %v":                                              "无法保存 %s：%v",
	"Saved %dx%d frame to %s":                                            "已将 %d×%d 的截图保存到 %s",
	"Import game screenshots":                                            "导入游戏截图",
	"Screenshots":                                                        "截图",
	"The clipboard does not contain an image.":                           "剪贴板中没有图片。",
	"Reading screenshot…":                                                "正在识别截图…",
	"load OCR assets: %w":                                                "无法加载文字识别资源：%w",
	"Unreadable item":                                                    "未识别的商品",
	"%d added · %d in draft":                                             "新增 %d 件 · 草稿共 %d 件",
	"Screenshot not read":                                                "无法识别截图",
	"Already in draft":                                                   "商品已在草稿中",
	"No items found":                                                     "未找到商品",
	"add at least one item":                                              "请至少添加一件商品",
	"enter one item name on row %d":                                      "请在第 %d 行填写一个商品名",
	"Loading listings…":                                                  "正在加载商品…",
	"Could not load listings: %s":                                        "无法加载商品：%s",
	"%d results · refreshed %s":                                          "共 %d 条结果 · %s 更新",
	"Set the shop owner’s UID before publishing.":                        "发布前请填写店主 UID。",
	"The site accepts at most 50 items per submission.":                  "网站每次最多接受 50 件商品。",
	"The site accepts nicknames up to 15 characters.":                    "网站要求昵称不超过 15 个字符。",
	"The site expects an eight-character Star Code.":                     "网站要求星球码为 8 个字符。",
	"The site accepts item names up to 15 characters: %s":                "网站要求商品名不超过 15 个字符：%s",
	"Publish to Starlight Station?":                                      "发布到星光小站？",
	"Publish %d items to %s?":                                            "将 %d 件商品发布到 %s？",
	"Publish":                                                            "发布",
	"Publishing…":                                                        "正在发布…",
	"Published %d items for %s.":                                         "已为 %[2]s 发布 %[1]d 件商品。",
	"enter a UID or Star Code":                                           "请输入 UID 或星球码",
	"UID must be nine digits":                                            "UID 必须是 9 位数字",
	"shop title found, but no complete item labels were detected":        "找到了商店标题，但没有识别到完整的商品标签",
	"neither the shop grid nor the purchase prompt was recognized":       "未识别到商店商品列表或购买提示",
	"switch to Petit Planet (星布谷地) before capturing":                     "请先切换到「星布谷地」，再截图",
	"keep the entire game client visible and uncovered before capturing": "请确保游戏画面完整可见且未被遮挡，再截图",
	"Petit Planet lost focus before capture":                             "截图前「星布谷地」失去焦点",
	"Petit Planet lost focus during capture":                             "截图时「星布谷地」失去焦点",
	"game capture is black; try windowed or borderless mode, or import a screenshot":     "截图为黑屏，请尝试窗口或无边框模式，也可导入截图",
	"publication not confirmed; check the site before submitting again":                  "未确认发布成功，请先到网站核实，再决定是否重新提交",
	"site rejected publication: %s":                                                      "网站拒绝发布：%s",
	"shop returned HTTP %d":                                                              "网站返回 HTTP %d",
	"site did not return listings":                                                       "网站没有返回商品列表",
	"shop response exceeded %d bytes":                                                    "网站响应超过 %d 字节",
	"wait for game capture composition: HRESULT 0x%08x":                                  "等待游戏画面合成失败：HRESULT 0x%08x",
	"get the game client rectangle: %w":                                                  "无法获取游戏窗口区域：%w",
	"the game has no visible client area":                                                "游戏没有可见画面",
	"the game client image is too large to capture":                                      "游戏画面过大，无法截图",
	"check the visible game client area":                                                 "无法检查游戏可见区域",
	"locate game client on screen: %w":                                                   "无法定位游戏窗口：%w",
	"open the screen device context":                                                     "无法访问屏幕画面",
	"create a device context for the game capture":                                       "无法创建截图绘图环境",
	"allocate the game capture bitmap: %w":                                               "无法分配截图位图：%w",
	"select the game capture bitmap":                                                     "无法选用截图位图",
	"copy the game client pixels: %w":                                                    "无法复制游戏画面：%w",
	"flush the game pixel copy":                                                          "无法完成游戏画面复制",
	" · Catalog price %d":                                                                " · 图鉴价格 %d",
	" · Capture diagnostic":                                                              " · 截图诊断",
	"Shop owner UID: %s\nNickname: %s\nStar Code: %s\n\n%s":                              "店主 UID：%s\n昵称：%s\n星球码：%s\n\n%s",
	"This draft contains items from before today’s shop reset. Verify availability.\n\n": "草稿中有今天商店重置前的商品，请确认仍在售。\n\n",
}
