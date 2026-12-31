package wallet

import (
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestNewsWindowAndLimit(t *testing.T) {
	now := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	cache := newsState{}
	for i := -1; i <= 8; i++ {
		id := strconv.Itoa(i)
		cache.items = append(cache.items, headline{Link: "https://news.example/" + id, Title: id, Published: now.Add(-time.Duration(i) * time.Hour), upper: words("NVDA")})
	}
	got := cache.matches([]subject{topic("NVDA", "", "", ""), topic("NV", "", "", "")}, now)
	if len(got) != 6 || got[0].Title != "0" || got[5].Title != "5" || !slices.Equal(got[0].Symbols, []string{"NVDA"}) {
		t.Fatalf("unexpected news window or ticker: %+v", got)
	}
}

func TestNewsUsesOnlyRelevantRecentPublisherLinks(t *testing.T) {
	src := newsSource{name: "Example", host: "news.example"}
	data := []byte(`<rss><channel>
	<item><title>Microsoft and the S&amp;P 500</title><link>https://news.example/1</link><pubDate>Wed, 30 Dec 2026 12:00:00 GMT</pubDate></item>
	<item><title>Another headline about Microsoft</title><link>https://news.example/1</link><pubDate>2026-12-30 11:00:00</pubDate></item>
	<item><title>Microsoft</title><link>https://news.example.invalid/2</link><pubDate>2026-12-30 10:00:00</pubDate></item>
	<item><title>Microsoft</title><link>javascript:example</link><pubDate>2026-12-30 10:00:00</pubDate></item>
	<item><title>Markets and pineapples</title><link>https://news.example/3</link><pubDate>2026-12-30 09:00:00</pubDate></item>
	<item><title>Fund news</title><description>New MSCI World tracking funds</description><link>https://news.example/4</link><pubDate>2026-12-30 08:00:00</pubDate></item>
	<item><title>Microsoft earnings</title><link>https://news.example/5</link><pubDate>2026-11-15 08:00:00</pubDate></item>
	</channel></rss>`)
	items, err := parseNews(data, src)
	if err != nil || len(items) != 5 {
		t.Fatalf("publisher validation: %v, %d stories", err, len(items))
	}
	cache := newsState{items: items}
	now := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	subjects := []subject{topic("AAPL", "", "", ""), topic("MSFT", "", "", ""), topic("TEST", "Example Core S&P 500 UCITS ETF", "", ""), topic("INDEX", "", "", "MSCI World")}
	got := cache.matches(subjects, now)
	if len(got) != 2 || !slices.Equal(got[0].Symbols, []string{"MSFT", "TEST"}) || !slices.Equal(got[1].Symbols, []string{"INDEX"}) {
		t.Fatalf("unexpected matches: %+v", got)
	}
	if got := cache.matches([]subject{topic("OTHER", "", "MSFT.US", "")}, now); len(got) != 1 || !slices.Equal(got[0].Symbols, []string{"OTHER"}) {
		t.Fatalf("shared feed leaked prior matches: %+v", got)
	}
}
