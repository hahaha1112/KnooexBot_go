package konnex

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
)

func LoadLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func MaskAddress(address string) string {
	if len(address) < 12 {
		return address
	}
	return address[:6] + strings.Repeat("*", 6) + address[len(address)-6:]
}

func (b *Bot) Logf(format string, args ...any) {
	ts := time.Now().In(b.location).Format("01/02/06 15:04:05 MST")
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("[ %s ] | %s\n", ts, msg)
}
