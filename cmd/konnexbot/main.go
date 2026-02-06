package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hahaha1112/KnooexBot_go/internal/konnex"
)

func main() {
	var (
		accountsPath    = flag.String("accounts", "", "path to accounts.txt (private keys, one per line)")
		proxiesPath     = flag.String("proxies", "", "path to proxy.txt (optional, one per line)")
		useProxyFlag    = flag.Bool("use-proxy", false, "use proxies from -proxies")
		rotateProxyFlag = flag.Bool("rotate-proxy", false, "rotate proxy when a proxy fails connectivity check")
		once            = flag.Bool("once", false, "run once (do not wait 24h and loop)")
	)
	flag.Parse()

	location, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		location = time.FixedZone("WIB", 7*60*60)
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	bot := konnex.NewBot(konnex.BotConfig{
		Location: location,
		Rand:     rng,
	})

	accountsFile := resolveInputPath(*accountsPath, "accounts.txt")
	accounts, err := konnex.LoadLines(accountsFile)
	if err != nil {
		bot.Logf("Failed To Load Accounts: %v", err)
		os.Exit(1)
	}
	if len(accounts) == 0 {
		bot.Logf("No accounts found in %s", accountsFile)
		os.Exit(1)
	}

	useProxy := *useProxyFlag
	rotateProxy := *rotateProxyFlag

	if !flagIsExplicit("use-proxy") {
		useProxy = promptChoiceBool(
			"1. Run With Proxy\n2. Run Without Proxy\nChoose [1/2] -> ",
			map[string]bool{"1": true, "2": false},
		)
	}
	if useProxy && !flagIsExplicit("rotate-proxy") {
		rotateProxy = promptChoiceBool("Rotate Invalid Proxy? [y/n] -> ", map[string]bool{"y": true, "n": false})
	}

	bot.SetProxyMode(useProxy, rotateProxy)
	if useProxy {
		proxiesFile := resolveInputPath(*proxiesPath, "proxy.txt")
		proxies, err := konnex.LoadLines(proxiesFile)
		if err != nil {
			bot.Logf("Failed To Load Proxies: %v", err)
			os.Exit(1)
		}
		bot.SetProxies(proxies)
	}

	bot.Logf("Account's Total: %d", len(accounts))
	if useProxy {
		bot.Logf("Proxies Total  : %d", bot.ProxiesCount())
	}

	ctx := context.Background()

	for {
		for _, pk := range accounts {
			privateKey := strings.TrimSpace(pk)
			if privateKey == "" {
				continue
			}

			address, err := konnex.AddressFromPrivateKey(privateKey)
			if err != nil {
				bot.Logf("Status  : Invalid Private Key - %v", err)
				continue
			}

			bot.PrintAccountHeader(address)

			if err := bot.ProcessAccount(ctx, privateKey, address); err != nil {
				bot.Logf("Error: %v", err)
			}

			time.Sleep(time.Duration(2_000+rng.Intn(1_000)) * time.Millisecond)
		}

		if *once {
			break
		}

		bot.Logf(strings.Repeat("=", 72))
		wait24h()
	}
}

func resolveInputPath(explicit string, fileName string) string {
	if explicit != "" {
		return explicit
	}

	cwd, err := os.Getwd()
	if err == nil {
		if found := findUpwardsFile(cwd, fileName, 10); found != "" {
			return found
		}
	}

	return fileName
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(filepath.Clean(path))
	return err == nil
}

func findUpwardsFile(startDir, fileName string, maxDepth int) string {
	if maxDepth < 0 {
		maxDepth = 0
	}

	dir := filepath.Clean(startDir)
	for i := 0; i <= maxDepth; i++ {
		candidate := filepath.Join(dir, fileName)
		if fileExists(candidate) {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func flagIsExplicit(name string) bool {
	explicit := false
	flag.CommandLine.Visit(func(f *flag.Flag) {
		if f.Name == name {
			explicit = true
		}
	})
	return explicit
}

func promptChoiceBool(prompt string, mapping map[string]bool) bool {
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print(prompt)
		text, _ := reader.ReadString('\n')
		text = strings.ToLower(strings.TrimSpace(text))
		if v, ok := mapping[text]; ok {
			return v
		}
	}
}

func wait24h() {
	delay := 24 * time.Hour
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	start := time.Now()
	for {
		<-ticker.C
		elapsed := time.Since(start)
		if elapsed >= delay {
			fmt.Print("\r")
			return
		}
		remaining := delay - elapsed
		h := int(remaining.Hours())
		m := int(remaining.Minutes()) % 60
		s := int(remaining.Seconds()) % 60
		fmt.Printf("\r[ Wait for %02d:%02d:%02d... ] | All Accounts Have Been Processed...", h, m, s)
	}
}
