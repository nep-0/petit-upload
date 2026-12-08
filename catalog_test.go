package main

import (
	"slices"
	"strings"
	"testing"
)

func exampleCatalog() catalog {
	c := make(catalog)
	for _, name := range strings.Fields(`蓝色创可贴 色创可贴 白色创可贴 萤石墙砖 石园方门墙 简易火盆架 榴红背带裙 白色编织挂毯 粉眠恐龙睡衣
 菠萝 番茄 土豆 胡萝卜 菠萝种子 番茄种子 土豆种子 胡萝卜种子 李树种子 禾夏花树种子 杉树种子
 白雏菊种子 黄雏菊种子 青雏菊种子 白朱顶红种子 橘朱顶红种子 红朱顶红种子
 白百合种子 黄百合种子 青百合种子 白帝王花种子 紫帝王花种子 红帝王花种子
 卷心菜种子 甜瓜种子 玉米种子 水稻种子 小麦种子 甲乙 甲乙丙 丙丁 丁 蓝条纹T恤 蓝条纹T恤1100`) {
		c[name] = "1/12/icon.png"
	}
	return c
}

func TestCatalogResolve(t *testing.T) {
	c := exampleCatalog()
	for _, tc := range []struct{ raw, want string }{
		{"蓝色创可贴可", "蓝色创可贴"}, {"荧石墙砖", "萤石墙砖"},
		{"石园方门墙-140", "石园方门墙"}, {"简易火盆架 190", "简易火盆架"}, {"榴红背带裙1100", "榴红背带裙"},
		{"石园方门墙-140r", "石园方门墙"}, {"粉眠恐龙睡衣-1.75w-商店内", "粉眠恐龙睡衣"},
		{"粉眠恐龙睡衣－１.７５Ｗ－商店外", "粉眠恐龙睡衣"},
		{"粉眠恐龙睡衣-1.75w-别来", ""}, {"粉眠恐龙睡衣-商店内", ""},
		{"蓝条纹Ｔ恤１１００", "蓝条纹T恤1100"},
		{"菠萝/番茄/土豆/胡萝卜种子", "菠萝种子 番茄种子 土豆种子 胡萝卜种子"},
		{"李树/禾夏花树/杉树种子", "李树种子 禾夏花树种子 杉树种子"},
		{"朱顶红种子（三色）", "白朱顶红种子 橘朱顶红种子 红朱顶红种子"},
		{"三色雏菊种子", "白雏菊种子 黄雏菊种子 青雏菊种子"},
		{"雏菊种子 白、黄、青", "白雏菊种子 黄雏菊种子 青雏菊种子"},
		{"百合种子（白/黄/青）", "白百合种子 黄百合种子 青百合种子"},
		{"帝王花种子（白，紫，红）", "白帝王花种子 紫帝王花种子 红帝王花种子"},
		{"卷心菜种子甜瓜种子玉米种子", "卷心菜种子 甜瓜种子 玉米种子"},
		{"水稻种子 小麦种子 番茄种子", "水稻种子 小麦种子 番茄种子"},
		{"番茄种子，小麦种子", "番茄种子 小麦种子"},
		{"甲乙丙丁", ""}, {"番茄种子/不存在种子", ""}, {"百合种子（白/紫）", ""},
		{"两色雏菊种子", ""}, {"绿色创可贴", ""},
	} {
		if got, want := c.resolve(tc.raw).names, strings.Fields(tc.want); !slices.Equal(got, want) {
			t.Errorf("resolve(%q) = %q, want %q", tc.raw, got, want)
		}
	}
	c["莹石墙砖"] = "1/12/icon.png"
	if got := c.resolve("荧石墙砖").names; len(got) != 0 {
		t.Errorf("ambiguous correction matched %q", got)
	}
}

func TestCatalogCheckOCR(t *testing.T) {
	c := exampleCatalog()
	for _, tc := range []struct{ raw, name, suggestion string }{
		{"白色编织挂毯-", "白色编织挂毯", ""},
		{"白色编织挂毯－", "白色编织挂毯", ""},
		{"荧石墙砖", "荧石墙砖", "萤石墙砖"},
		{"蓝色创可贴可", "蓝色创可贴可", "蓝色创可贴"},
		{"绿色创可贴", "绿色创可贴", ""},
		{"百合种子（白/黄/青）", "百合种子（白/黄/青）", ""},
		{"新商品-", "新商品-", ""},
	} {
		if name, suggestion := c.checkOCR(tc.raw); name != tc.name || suggestion != tc.suggestion {
			t.Errorf("checkOCR(%q) = (%q, %q), want (%q, %q)", tc.raw, name, suggestion, tc.name, tc.suggestion)
		}
	}
	if name, suggestion := (catalog(nil)).checkOCR("白色编织挂毯-"); name != "白色编织挂毯-" || suggestion != "" {
		t.Errorf("without a catalog got (%q, %q), want unaltered OCR", name, suggestion)
	}
}
