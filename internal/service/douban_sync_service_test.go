package service

import (
	"testing"
	"time"
)

func TestExtractReleaseDate_Movie1300334(t *testing.T) {
	// 来自 https://movie.douban.com/subject/1300334/ 的真实 info 片段
	html := `
            <span class="pl">制片国家/地区:</span> 法国 / 美国<br>
            <span class="pl">语言:</span> 英语 / 法语<br>
            <span class="pl">上映日期:</span> <span property="v:initialReleaseDate" content="1988-10-19(法国)">1988-10-19(法国)</span><br>
            <span class="pl">片长:</span> 97分钟<br>
`

	got := extractReleaseDate(html)
	if got == nil {
		t.Fatal("expected release date, got nil")
	}

	want := time.Date(1988, 10, 19, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("release date = %v, want %v", got, want)
	}
}

func TestExtractReleaseDate_TVFirstBroadcast(t *testing.T) {
	html := `<span class="pl">首播:</span> <span property="v:initialReleaseDate" content="2007-01-02">2007-01-02(中国大陆)</span><br>`
	got := extractReleaseDate(html)
	if got == nil {
		t.Fatal("expected release date, got nil")
	}
	want := time.Date(2007, 1, 2, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("release date = %v, want %v", got, want)
	}
}

func TestExtractFieldWithAttrs_DoubleQuotes(t *testing.T) {
	html := `<span><span class="pl">导演</span>: <span class="attrs"><a href="/personage/1/" rel="v:directedBy">让-雅克·阿诺</a></span></span><br>`
	got := extractFieldWithAttrs(html, "导演")
	if got != "让-雅克·阿诺" {
		t.Fatalf("director = %q, want %q", got, "让-雅克·阿诺")
	}
}
