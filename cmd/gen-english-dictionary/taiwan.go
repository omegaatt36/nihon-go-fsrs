package main

import (
	"slices"
	"strings"
)

var taiwanWording = strings.NewReplacer(
	"報道", "報導", "熒光", "螢光", "公共汽車", "公車", "土豆", "馬鈴薯", "西紅柿", "番茄", "衛生間", "洗手間", "生活水平", "生活水準", "水平極低", "水準極低",
	"質量控制", "品質管制", "質量管理", "品質管理", "生活質量", "生活品質", "低質量", "低品質", "質量差", "品質差", "質量極", "品質極", "質量上", "品質上",
)

var notInTaiwan = []string{"巴剎", "公安"}

func inTaiwan(words []string) []string {
	arithmetic := slices.ContainsFunc(words, func(w string) bool { return strings.Contains(w, "計算器") || strings.Contains(w, "加法") })
	quality := slices.Contains(words, "品質")
	taiwan := slices.Contains(words, "臺灣")
	var out []string
	for _, word := range words {
		word = taiwanWording.Replace(word)
		if !arithmetic {
			word = strings.ReplaceAll(word, "計算機", "電腦")
		}
		if slices.Contains(notInTaiwan, word) || slices.Contains(out, word) || quality && word == "質量" || taiwan && word != "臺灣" {
			continue
		}
		out = append(out, word)
	}
	return out
}
