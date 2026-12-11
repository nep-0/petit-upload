package main

import (
	"slices"
	"strings"
	"testing"
)

func exampleCatalog() catalog {
	c := make(catalog)
	for _, name := range strings.Fields(`蓝色创可贴 色创可贴 白色创可贴 萤石墙砖 石园方门墙 简易火盆架 榴红背带裙 白色编织挂毯 粉眠恐龙睡衣
菠萝种子 番茄种子 土豆种子 胡萝卜种子 白百合种子 黄百合种子 青百合种子 蓝条纹T恤 蓝条纹T恤1100`) {
		c[name] = "1/12/icon.png"
	}
	return c
}

func TestCatalogCheckOCR(t *testing.T) {
	c := exampleCatalog()
	for _, tc := range []struct{ raw, name, suggestion string }{
		{"白色编织挂毯-", "白色编织挂毯", ""},
		{"白色编织挂毯－", "白色编织挂毯", ""},
		{"石园方门墙-140r", "石园方门墙", ""},
		{"粉眠恐龙睡衣－１.７５Ｗ－商店外", "粉眠恐龙睡衣", ""},
		{"蓝条纹Ｔ恤１１００", "蓝条纹T恤1100", ""},
		{"菠萝/番茄/土豆/胡萝卜种子", "菠萝/番茄/土豆/胡萝卜种子", ""},
		{"荧石墙砖", "荧石墙砖", "萤石墙砖"},
		{"蓝色创可贴可", "蓝色创可贴可", "蓝色创可贴"},
		{"绿色创可贴", "绿色创可贴", ""},
		{"百合种子（白/黄/青）", "百合种子（白/黄/青）", ""},
		{"新商品-", "新商品-", ""},
	} {
		if name, suggestions := c.checkOCR(tc.raw); name != tc.name || !slices.Equal(suggestions, strings.Fields(tc.suggestion)) {
			t.Errorf("checkOCR(%q) = (%q, %q), want (%q, %q)", tc.raw, name, suggestions, tc.name, tc.suggestion)
		}
	}
	if name, suggestions := (catalog(nil)).checkOCR("白色编织挂毯-"); name != "白色编织挂毯-" || len(suggestions) != 0 {
		t.Errorf("without a catalog got (%q, %q), want unaltered OCR", name, suggestions)
	}
	c["莹石墙砖"] = "1/12/icon.png"
	if name, suggestions := c.checkOCR("荧石墙砖"); name != "荧石墙砖" || len(suggestions) != 0 {
		t.Errorf("ambiguous correction = (%q, %q), want unaltered OCR", name, suggestions)
	}
}

func TestCatalogGiftBoxOCR(t *testing.T) {
	c := catalog{"未来创想礼盒·二": "1/12/icon.png", "未来创想礼盒·四": "1/12/icon.png"}
	for _, tc := range []struct{ raw, name, suggestions string }{
		{"禾夏创想礼盒*一", "禾夏创想礼盒·一", ""},
		{"禾夏创想礼盒·二", "禾夏创想礼盒·二", ""},
		{"禾夏创想礼盒三", "禾夏创想礼盒·三", ""},
		{"塔法创想礼盒 . 一", "塔法创想礼盒·一", ""},
		{"塔法创想礼盒•二", "塔法创想礼盒·二", ""},
		{"塔法创想礼盒＊三", "塔法创想礼盒·三", ""},
		{"禾夏创想礼盒·2", "禾夏创想礼盒·2", "禾夏创想礼盒·二"},
		{"塔法创想礼盒３", "塔法创想礼盒３", "塔法创想礼盒·三"},
		{"塔法创想礼盒·", "塔法创想礼盒·", "塔法创想礼盒·一 塔法创想礼盒·二 塔法创想礼盒·三"},
		{"禾夏创想礼盒·日", "禾夏创想礼盒·日", "禾夏创想礼盒·一 禾夏创想礼盒·二 禾夏创想礼盒·三"},
		{"塔法创想礼盒·四", "塔法创想礼盒·四", ""},
		{"塔法创想礼盒*四", "塔法创想礼盒·四", ""},
		{"塔法创想礼盒·4", "塔法创想礼盒·4", "塔法创想礼盒·四"},
		{"塔法创想礼盒·11", "塔法创想礼盒·11", ""},
		{"其他创想礼盒*一", "其他创想礼盒·一", ""},
		{"其他创想礼盒十", "其他创想礼盒·十", ""},
		{"其他创想礼盒*十一", "其他创想礼盒·十一", ""},
		{"其他创想礼盒•二十五", "其他创想礼盒·二十五", ""},
		{"其他创想礼盒·?", "其他创想礼盒·?", ""},
		{"未来创想礼盒·?", "未来创想礼盒·?", "未来创想礼盒·二 未来创想礼盒·四"},
		{"创想礼盒*一", "创想礼盒*一", ""},
		{"备注:禾夏创想礼盒*一", "备注:禾夏创想礼盒*一", ""},
	} {
		name, suggestions := c.checkOCR(tc.raw)
		if name != tc.name || !slices.Equal(suggestions, strings.Fields(tc.suggestions)) {
			t.Errorf("checkOCR(%q) = (%q, %q), want (%q, %q)", tc.raw, name, suggestions, tc.name, tc.suggestions)
		}
	}
}
