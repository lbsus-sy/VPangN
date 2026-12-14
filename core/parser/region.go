package parser

import (
	"strings"

	"github.com/vpangn/vpangn/core/schema"
)

type regionRule struct {
	code     string
	flag     string
	keywords []string
}

var regionRules = []regionRule{
	{code: "HK", flag: "🇭🇰", keywords: []string{"🇭🇰", "香港", "hong kong", "hongkong", "hk", "hkg"}},
	{code: "TW", flag: "🇹🇼", keywords: []string{"🇹🇼", "台灣", "臺灣", "taiwan", "taipei", "tw", "tpe"}},
	{code: "JP", flag: "🇯🇵", keywords: []string{"🇯🇵", "日本", "東京", "大阪", "东京", "japan", "tokyo", "osaka", "jp", "nrt", "kix"}},
	{code: "KR", flag: "🇰🇷", keywords: []string{"🇰🇷", "韓國", "韩国", "首爾", "首尔", "korea", "seoul", "kr", "icn"}},
	{code: "SG", flag: "🇸🇬", keywords: []string{"🇸🇬", "新加坡", "獅城", "狮城", "singapore", "sg", "sin"}},
	{code: "US", flag: "🇺🇸", keywords: []string{"🇺🇸", "美國", "美国", "洛杉磯", "洛杉矶", "矽谷", "硅谷", "紐約", "纽约", "西雅圖", "西雅图", "united states", "america", "los angeles", "san jose", "seattle", "new york", "usa", "us", "lax", "sjc", "sea"}},
	{code: "GB", flag: "🇬🇧", keywords: []string{"🇬🇧", "英國", "英国", "倫敦", "伦敦", "united kingdom", "britain", "london", "uk", "gb", "lhr"}},
	{code: "DE", flag: "🇩🇪", keywords: []string{"🇩🇪", "德國", "德国", "法蘭克福", "法兰克福", "germany", "frankfurt", "de", "fra"}},
	{code: "FR", flag: "🇫🇷", keywords: []string{"🇫🇷", "法國", "法国", "巴黎", "france", "paris", "fr", "cdg"}},
	{code: "NL", flag: "🇳🇱", keywords: []string{"🇳🇱", "荷蘭", "荷兰", "阿姆斯特丹", "netherlands", "amsterdam", "nl", "ams"}},
	{code: "CA", flag: "🇨🇦", keywords: []string{"🇨🇦", "加拿大", "多倫多", "溫哥華", "canada", "toronto", "vancouver", "ca"}},
	{code: "AU", flag: "🇦🇺", keywords: []string{"🇦🇺", "澳洲", "澳大利亞", "雪梨", "悉尼", "australia", "sydney", "melbourne", "au"}},
	{code: "IN", flag: "🇮🇳", keywords: []string{"🇮🇳", "印度", "孟買", "india", "mumbai", "in"}},
	{code: "TR", flag: "🇹🇷", keywords: []string{"🇹🇷", "土耳其", "伊斯坦堡", "turkey", "istanbul", "tr"}},
	{code: "MY", flag: "🇲🇾", keywords: []string{"🇲🇾", "馬來西亞", "马来西亚", "吉隆坡", "malaysia", "my"}},
	{code: "TH", flag: "🇹🇭", keywords: []string{"🇹🇭", "泰國", "泰国", "曼谷", "thailand", "bangkok", "th"}},
	{code: "VN", flag: "🇻🇳", keywords: []string{"🇻🇳", "越南", "胡志明", "vietnam", "vn"}},
	{code: "RU", flag: "🇷🇺", keywords: []string{"🇷🇺", "俄羅斯", "俄罗斯", "莫斯科", "russia", "moscow", "ru"}},
	{code: "CH", flag: "🇨🇭", keywords: []string{"🇨🇭", "瑞士", "蘇黎世", "switzerland", "zurich", "ch"}},
}

// DetectRegion identifies country code and flag emoji from a node's display tag.
func DetectRegion(tag string) schema.NodeRegion {
	if strings.TrimSpace(tag) == "" {
		return schema.NodeRegion{}
	}
	lower := strings.ToLower(tag)
	tokens := tokenizeRegionWords(lower)

	for _, r := range regionRules {
		for _, kw := range r.keywords {
			if len(kw) <= 3 && isASCIIAlpha(kw) {
				if tokens[kw] {
					return schema.NodeRegion{CountryCode: r.code, FlagEmoji: r.flag, AutoDetected: true}
				}
			} else if strings.Contains(lower, kw) {
				return schema.NodeRegion{CountryCode: r.code, FlagEmoji: r.flag, AutoDetected: true}
			}
		}
	}
	return schema.NodeRegion{}
}

func tokenizeRegionWords(s string) map[string]bool {
	tokens := make(map[string]bool)
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			tokens[cur.String()] = true
			cur.Reset()
		}
	}
	for _, r := range s {
		if r >= 'a' && r <= 'z' {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

func isASCIIAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}
