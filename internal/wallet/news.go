package wallet

import (
	"context"
	"encoding/xml"
	"errors"
	"html"
	"log"
	"net/mail"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

type newsSource struct{ name, host, feed string }

var sources = []newsSource{
	{"MarketWatch", "www.marketwatch.com", "https://feeds.content.dowjones.io/public/rss/mw_topstories"},
	{"ETF Trends", "www.etftrends.com", "https://www.etftrends.com/feed/"},
	{"Investing.com", "www.investing.com", "https://www.investing.com/rss/news_25.rss"},
}

type headline struct {
	Title     string    `json:"title"`
	Link      string    `json:"link"`
	Source    string    `json:"source"`
	Published time.Time `json:"published"`
	Symbols   []string  `json:"symbols"`
	words     string
	upper     string
}
type newsState struct {
	items  []headline
	status string
}

// Shared cache contains only public data. No security identifier enters a feed request.
var publicNews atomic.Pointer[newsState]
var tags = regexp.MustCompile(`<[^>]*>`)
var separators = regexp.MustCompile(`[^\pL\pN]+`)

func words(text string) string {
	return " " + strings.TrimSpace(separators.ReplaceAllString(text, " ")) + " "
}

func parseNews(data []byte, src newsSource) ([]headline, error) {
	var rss struct {
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			Date        string `xml:"pubDate"`
			Description string `xml:"description"`
		} `xml:"channel>item"`
	}
	if xml.Unmarshal(data, &rss) != nil {
		return nil, errors.New("invalid RSS")
	}
	items := []headline{}
	for _, r := range rss.Items {
		link, err := url.Parse(strings.TrimSpace(r.Link))
		if err != nil || link.Scheme != "https" || link.Host != src.host || link.User != nil {
			continue
		}
		date, err := mail.ParseDate(r.Date)
		if err != nil {
			date, err = time.Parse(time.DateTime, r.Date)
		}
		if err != nil {
			continue
		}
		title := strings.TrimSpace(tags.ReplaceAllString(html.UnescapeString(r.Title), " "))
		if title == "" || len(title) > 600 {
			continue
		}
		description := tags.ReplaceAllString(html.UnescapeString(r.Description), " ")
		if len(description) > 600 {
			description = description[:600]
		}
		text := words(title + " " + description)
		items = append(items, headline{Title: title, Link: link.String(), Source: src.name, Published: date.UTC(), words: strings.ToLower(text), upper: text})
	}
	if len(items) == 0 {
		return nil, errors.New("no usable RSS items")
	}
	return items, nil
}

func RefreshNews(ctx context.Context) {
	if os.Getenv("OFFLINE") == "true" {
		publicNews.Store(&newsState{status: "News disabled in offline mode."})
		return
	}
	for {
		next := &newsState{}
		for _, src := range sources {
			data, err := fetch(ctx, src.feed)
			var items []headline
			if err == nil {
				items, err = parseNews(data, src)
			}
			if err != nil {
				log.Printf("News refresh (%s): %v", src.name, err)
				next.status = "Some news sources are unavailable."
				continue
			}
			next.items = append(next.items, items...)
			log.Printf("News refresh (%s): %d headlines", src.name, len(items))
		}
		if len(next.items) == 0 {
			next.status = "News sources unavailable. Retrying hourly."
		}
		sort.SliceStable(next.items, func(i, j int) bool { return next.items[i].Published.After(next.items[j].Published) })
		publicNews.Store(next)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

type heldSymbol struct{ space, symbol string }

var companySuffix = regexp.MustCompile(`(?i)(,?\s+(inc|corp|corporation|plc|ag|se|ltd|class [a-z])\.?)+$`)
var commonNewsNames = map[string]string{
	"IE00B4L5Y983": "MSCI World", "IE00BK5BQT80": "FTSE All World", "IE00B5BMR087": "S&P 500",
	"AAPL": "Apple", "MSFT": "Microsoft", "NVDA": "Nvidia", "TSLA": "Tesla", "AMZN": "Amazon",
	"GOOG": "Google,Alphabet", "GOOGL": "Google,Alphabet", "META": "Meta Platforms",
	"SPY": "S&P 500", "VOO": "S&P 500", "IVV": "S&P 500", "SPX": "S&P 500", "SP500": "S&P 500",
	"QQQ": "Nasdaq 100", "NDX": "Nasdaq 100", "DJI": "Dow Jones", "DIA": "Dow Jones",
	"VUAA": "S&P 500", "CSPX": "S&P 500", "VUSA": "S&P 500", "SXR8": "S&P 500",
	"VWCE": "FTSE All World", "VWRL": "FTSE All World", "IWDA": "MSCI World", "EUNL": "MSCI World",
}
var benchmarks = []string{"S&P 500", "MSCI World", "MSCI Europe", "MSCI Emerging Markets", "FTSE All World", "FTSE 100", "Nasdaq 100", "Euro Stoxx 50", "DAX", "Dow Jones"}

type subject struct {
	symbol  string
	ticker  string
	phrases []string
}

func topic(symbol, name, ticker, keywords string) subject {
	if ticker == "" {
		ticker = symbol
	}
	ticker, _, _ = strings.Cut(ticker, ".")
	t := subject{symbol: symbol}
	if len(ticker) >= 2 && ticker != "ETF" && ticker != "ETFS" {
		t.ticker = words(ticker)
	}
	name = companySuffix.ReplaceAllString(strings.TrimSpace(name), "")
	label := strings.ToLower(words(name))
	for _, b := range benchmarks {
		if strings.Contains(label, strings.ToLower(words(b))) {
			t.phrases = append(t.phrases, strings.ToLower(words(b)))
		}
	}
	terms := strings.Split(commonNewsNames[ticker]+","+keywords, ",")
	for _, term := range append(terms, name) {
		term = strings.TrimSpace(term)
		if len(term) >= 3 && strings.TrimSpace(words(term)) != "" {
			t.phrases = append(t.phrases, strings.ToLower(words(term)))
		}
	}
	return t
}
func (t subject) matches(item headline) bool {
	if t.ticker != "" && strings.Contains(item.upper, t.ticker) {
		return true
	}
	for _, phrase := range t.phrases {
		if strings.Contains(item.words, phrase) {
			return true
		}
	}
	return false
}
func (state *newsState) matches(subjects []subject, now time.Time) []headline {
	results := []headline{}
	seen := map[string]bool{}
	for _, item := range state.items {
		if item.Published.After(now) || now.Sub(item.Published) > 7*24*time.Hour || seen[item.Link] || seen[item.Title] {
			continue
		}
		matched := map[string]bool{}
		for _, s := range subjects {
			if !matched[s.symbol] && s.matches(item) {
				item.Symbols = append(item.Symbols, s.symbol)
				matched[s.symbol] = true
			}
		}
		if len(item.Symbols) == 0 {
			continue
		}
		sort.Strings(item.Symbols)
		seen[item.Link], seen[item.Title] = true, true
		results = append(results, item)
		if len(results) == 6 {
			break
		}
	}
	return results
}
func (q *request) portfolioNews(held map[heldSymbol]string) (object, error) {
	settings, err := collect[struct{ Space, Symbol, Ticker, Keywords string }](q, `select space::text,symbol,coalesce(ticker,''),coalesce(keywords,'')
	from instruments full join news_aliases using(space,symbol) join members using(space)
	where person=$1 and ($2='personal' or space::text=$2)`, q.user, q.space)
	if err != nil {
		return nil, err
	}
	tickers, keywords := map[heldSymbol]string{}, map[heldSymbol]string{}
	for _, row := range settings {
		id := heldSymbol{row.Space, row.Symbol}
		tickers[id], keywords[id] = row.Ticker, row.Keywords
	}
	terms := map[string]string{}
	var subjects []subject
	for id, name := range held {
		subjects = append(subjects, topic(id.symbol, name, tickers[id], keywords[id]))
		if q.space == id.space {
			terms[id.symbol] = keywords[id]
		}
	}
	feed := publicNews.Load()
	if feed == nil {
		feed = &newsState{status: "News feeds are starting. Refresh shortly."}
	}
	return object{"items": feed.matches(subjects, time.Now()), "status": feed.status, "keywords": terms}, nil
}
func (q *request) newsKeywords() (any, error) {
	var in struct {
		Symbol   string
		Keywords *string
	}
	if err := q.read(&in); err != nil {
		return nil, err
	}
	if !symbolName.MatchString(in.Symbol) || in.Keywords == nil || len(*in.Keywords) > 200 {
		return nil, invalid("Choose a symbol and enter up to 200 bytes of keywords")
	}
	keywords := strings.TrimSpace(*in.Keywords)
	if keywords == "" {
		return ok, q.exec(`delete from news_aliases where space=$1 and symbol=$2`, q.space, in.Symbol)
	}
	for _, k := range strings.Split(keywords, ",") {
		if utf8.RuneCountInString(strings.TrimSpace(words(k))) < 3 {
			return nil, invalid("Use at least three characters per keyword or phrase")
		}
	}
	return ok, q.exec(`insert into news_aliases values($1,$2,$3) on conflict(space,symbol) do update set keywords=excluded.keywords`, q.space, in.Symbol, keywords)
}
