package main

import "testing"

func TestValidShopStarCode(t *testing.T) {
	for code, want := range map[string]bool{
		"": false, "12345678": false, "ABCD123": false, "ABCD12345": false,
		"ABCD123!": false, "星空123456": false, "A1234567": true, "ABCDEFGH": true,
	} {
		if got := validShopStarCode(code); got != want {
			t.Errorf("validShopStarCode(%q) = %t, want %t", code, got, want)
		}
	}
}

func TestMarkRejectedItems(t *testing.T) {
	good := &draftRow{Name: "萤石墙砖"}
	bad := &draftRow{Name: " 荧石墙砖 ", Suggestion: good.Name}
	second := &draftRow{Name: "无效测试物品"}
	d := &draft{Rows: []*draftRow{good, bad, second}}
	first := markRejectedItems(d, []string{second.Name, "荧石墙砖"})
	if first != bad || good.Rejection != "" || bad.Rejection == "" || second.Rejection == "" || bad.Suggestion != good.Name {
		t.Fatalf("marking rejected names did not preserve row order, accepted names, or catalog suggestions")
	}
	if first := markRejectedItems(d, []string{second.Name}); first != second || bad.Rejection != "" {
		t.Fatal("new validation results did not replace the old markers")
	}
}
