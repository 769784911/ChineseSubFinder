package xunlei_oracle

import (
	"strings"
	"testing"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/settings"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/unit_test_helper"
)

// 需要联网，CSF_TEST_NETWORK=1 才跑
func TestSearch(t *testing.T) {
	unit_test_helper.NeedNetwork(t)
	settings.SetConfigRootPath(t.TempDir())

	items, err := Search("SONE-499")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("SONE-499 should have results; empty means the endpoint or the JSON parsing changed")
	}
	found := false
	for _, it := range items {
		if it.Url == "" || it.Cid == "" {
			t.Fatalf("item without url/cid: %+v", it)
		}
		if strings.Contains(strings.ToUpper(it.Name), "SONE-499") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no item name contains SONE-499: %+v", items[0])
	}

	// 搜不到时应该是空列表而不是错误
	items, err = Search("ZZZZ-NOT-EXIST-9999")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("expected no results, got %d", len(items))
	}

	// 空关键词直接返回空
	if items, err = Search("  "); err != nil || len(items) != 0 {
		t.Fatalf("empty keyword: %v %d", err, len(items))
	}
}
