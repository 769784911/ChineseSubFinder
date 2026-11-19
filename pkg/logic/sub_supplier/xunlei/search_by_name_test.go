package xunlei

import (
	"strings"
	"testing"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/settings"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/unit_test_helper"
	"github.com/sirupsen/logrus"
)

// 名字搜索接口是这次改造的核心：它不走文件哈希，strm 影片也能用。
// 需要联网，CSF_TEST_NETWORK=1 才跑。
func TestSearchByName(t *testing.T) {
	unit_test_helper.NeedNetwork(t)
	settings.SetConfigRootPath(t.TempDir())

	s := &Supplier{log: logrus.New(), isAlive: true}

	items, err := s.SearchByName("SONE-499")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("SONE-499 should have results, empty means the endpoint or parsing changed")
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

	// 没有这个词的时候应该是空列表而不是错误
	items, err = s.SearchByName("ZZZZ-NOT-EXIST-9999")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("expected no results, got %d", len(items))
	}
}
