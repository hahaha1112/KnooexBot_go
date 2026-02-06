package konnex

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"time"
)

type BotConfig struct {
	Location *time.Location
	Rand     *rand.Rand
}

type Bot struct {
	apiHub     string
	apiTestnet string

	webID   string
	orgID   string
	rulesID string
	refCode string

	useProxy    bool
	rotateProxy bool
	proxies     []string
	proxyIndex  int

	accountProxies map[string]string // address -> proxyURL

	userAgents []string
	uaIndex    int
	headers    map[string]map[string]http.Header // address -> headerType -> header

	sessions map[string]*Session // address -> session

	location *time.Location
	rng      *rand.Rand
}

func NewBot(cfg BotConfig) *Bot {
	location := cfg.Location
	if location == nil {
		location = time.UTC
	}
	rng := cfg.Rand
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	return &Bot{
		apiHub:     "https://hub.konnex.world",
		apiTestnet: "https://konnex-ai.xyz",

		webID:   "7857ae2c-2ebf-4871-a775-349bcdc416ce",
		orgID:   "dbe51e03-92cc-4a5a-8d57-61c10753246b",
		rulesID: "0b0dacb4-9b51-4b3d-b42e-700959c47bf9",
		refCode: "VONSSY",

		accountProxies: map[string]string{},
		headers:        map[string]map[string]http.Header{},
		sessions:       map[string]*Session{},
		location:       location,
		rng:            rng,
		userAgents: []string{
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15",
			"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0.0.0 Safari/537.36 Edg/129.0.0.0",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36",
			"Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0",
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 OPR/117.0.0.0",
		},
	}
}

func (b *Bot) SetProxyMode(useProxy, rotateProxy bool) {
	b.useProxy = useProxy
	b.rotateProxy = rotateProxy
}

func (b *Bot) SetProxies(proxies []string) {
	b.proxies = nil
	for _, p := range proxies {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		b.proxies = append(b.proxies, p)
	}
}

func (b *Bot) ProxiesCount() int {
	return len(b.proxies)
}

func (b *Bot) PrintAccountHeader(address string) {
	separator := strings.Repeat("=", 25)
	b.Logf("%s[ %s ]%s", separator, MaskAddress(address), separator)
}

func (b *Bot) ProcessAccount(ctx context.Context, privateKeyHex, address string) error {
	proxyURL := ""
	if b.useProxy {
		proxyURL = b.getProxyForAddress(address)
	}

	connected, proxyURL, err := b.ensureConnection(ctx, address, proxyURL)
	if err != nil {
		return err
	}
	if !connected {
		return errors.New("connection not OK")
	}

	ok, err := b.login(ctx, privateKeyHex, address, proxyURL)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("login failed")
	}

	points, err := b.fetchPoints(ctx, address, proxyURL)
	if err != nil {
		b.Logf("Balance : Fetch Points Failed - %v", err)
	} else {
		b.Logf("Balance : %d Points", points)
	}

	checkedIn, err := b.checkIn(ctx, address, proxyURL)
	if err != nil {
		b.Logf("Check-In: Failed - %v", err)
	} else if checkedIn {
		b.Logf("Check-In: Success")
	}

	b.Logf("Testnet :")
	if err := b.doTestnetTask(ctx, address, proxyURL); err != nil {
		b.Logf("   Task    : Failed - %v", err)
	}

	return nil
}

func (b *Bot) getProxyForAddress(address string) string {
	if existing, ok := b.accountProxies[address]; ok && existing != "" {
		return existing
	}
	if len(b.proxies) == 0 {
		return ""
	}
	proxyURL := NormalizeProxyURL(b.proxies[b.proxyIndex])
	b.proxyIndex = (b.proxyIndex + 1) % len(b.proxies)
	b.accountProxies[address] = proxyURL
	return proxyURL
}

func (b *Bot) rotateProxyForAddress(address string) string {
	if len(b.proxies) == 0 {
		return ""
	}
	proxyURL := NormalizeProxyURL(b.proxies[b.proxyIndex])
	b.proxyIndex = (b.proxyIndex + 1) % len(b.proxies)
	b.accountProxies[address] = proxyURL
	delete(b.sessions, address)
	return proxyURL
}

func (b *Bot) ensureConnection(ctx context.Context, address, proxyURL string) (bool, string, error) {
	for {
		if proxyURL == "" {
			b.Logf("Proxy   : No Proxy")
		} else {
			b.Logf("Proxy   : %s", DisplayProxy(proxyURL))
		}

		ok, err := b.checkConnection(ctx, address, proxyURL)
		if ok {
			return true, proxyURL, nil
		}
		if err != nil {
			b.Logf("Status  : Connection Not 200 OK - %v", err)
		} else {
			b.Logf("Status  : Connection Not 200 OK")
		}

		if b.rotateProxy {
			proxyURL = b.rotateProxyForAddress(address)
			time.Sleep(1 * time.Second)
			continue
		}

		return false, proxyURL, nil
	}
}

func (b *Bot) headerFor(address, headerType string) http.Header {
	if _, ok := b.headers[address]; !ok {
		b.headers[address] = map[string]http.Header{}
	}
	if existing, ok := b.headers[address][headerType]; ok {
		return existing.Clone()
	}

	ua := b.userAgents[b.uaIndex]
	b.uaIndex = (b.uaIndex + 1) % len(b.userAgents)

	h := make(http.Header)
	h.Set("User-Agent", ua)
	h.Set("Accept-Language", "id-ID,id;q=0.9,en-US;q=0.8,en;q=0.7")
	h.Set("Cache-Control", "no-cache")
	h.Set("Pragma", "no-cache")

	switch headerType {
	case "hub":
		h.Set("Accept", "*/*")
		h.Set("Origin", "https://hub.konnex.world")
		h.Set("Referer", "https://hub.konnex.world/points")
	case "testnet":
		h.Set("Accept", "application/json, text/plain, */*")
		h.Set("Origin", "https://testnet.konnex.world")
		h.Set("Referer", "https://testnet.konnex.world/")
	default:
		panic(fmt.Sprintf("unknown header type: %s", headerType))
	}

	b.headers[address][headerType] = h
	return h.Clone()
}

func (b *Bot) sessionFor(address, proxyURL string, timeout time.Duration) (*Session, error) {
	if existing := b.sessions[address]; existing != nil {
		return existing, nil
	}

	s, err := NewSession(proxyURL, b.refCode, timeout)
	if err != nil {
		return nil, err
	}
	b.sessions[address] = s
	return s, nil
}
