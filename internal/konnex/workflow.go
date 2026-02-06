package konnex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (b *Bot) checkConnection(ctx context.Context, address, proxyURL string) (bool, error) {
	s, err := b.sessionFor(address, proxyURL, 15*time.Second)
	if err != nil {
		return false, err
	}
	req, err := NewGET("https://api.ipify.org?format=json", http.Header{})
	if err != nil {
		return false, err
	}
	resp, err := s.Client.Do(req.WithContext(ctx))
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200, nil
}

type csrfResponse struct {
	CSRFToken string `json:"csrfToken"`
}

func (b *Bot) fetchCSRF(ctx context.Context, address, proxyURL string) (string, error) {
	return Retry(ctx, 5, 5*time.Second, func() (string, error) {
		s, err := b.sessionFor(address, proxyURL, 60*time.Second)
		if err != nil {
			return "", err
		}

		headers := b.headerFor(address, "hub")
		req, err := NewGET(b.apiHub+"/api/auth/csrf", headers)
		if err != nil {
			return "", err
		}
		out, _, _, err := DoJSON[csrfResponse](ctx, s.Client, req)
		if err != nil {
			return "", err
		}
		if out.CSRFToken == "" {
			return "", errors.New("missing csrfToken")
		}
		return out.CSRFToken, nil
	})
}

func (b *Bot) login(ctx context.Context, privateKeyHex, address, proxyURL string) (bool, error) {
	csrfToken, err := b.fetchCSRF(ctx, address, proxyURL)
	if err != nil {
		b.Logf("Status  : Fetch Nonce Failed - %v", err)
		return false, nil
	}

	issuedAt := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	rawMessage, err := json.Marshal(struct {
		Domain    string `json:"domain"`
		Address   string `json:"address"`
		Statement string `json:"statement"`
		URI       string `json:"uri"`
		Version   string `json:"version"`
		ChainID   int    `json:"chainId"`
		Nonce     string `json:"nonce"`
		IssuedAt  string `json:"issuedAt"`
	}{
		Domain:    "hub.konnex.world",
		Address:   address,
		Statement: "Sign in to the app. Powered by Snag Solutions.",
		URI:       "https://hub.konnex.world",
		Version:   "1",
		ChainID:   1,
		Nonce:     csrfToken,
		IssuedAt:  issuedAt,
	})
	if err != nil {
		return false, err
	}

	message := strings.Join([]string{
		"hub.konnex.world wants you to sign in with your Ethereum account:",
		address,
		"",
		"Sign in to the app. Powered by Snag Solutions.",
		"",
		"URI: https://hub.konnex.world",
		"Version: 1",
		"Chain ID: 1",
		"Nonce: " + csrfToken,
		"Issued At: " + issuedAt,
	}, "\n")

	signature, err := SignEthereumMessage(privateKeyHex, message)
	if err != nil {
		return false, err
	}

	values := url.Values{
		"message":             []string{string(rawMessage)},
		"accessToken":         []string{signature},
		"signature":           []string{signature},
		"walletConnectorName": []string{"MetaMask"},
		"walletAddress":       []string{address},
		"redirect":            []string{"false"},
		"callbackUrl":         []string{"/protected"},
		"chainType":           []string{"evm"},
		"walletProvider":      []string{"undefined"},
		"csrfToken":           []string{csrfToken},
		"json":                []string{"true"},
	}

	ok, err := Retry(ctx, 5, 5*time.Second, func() (bool, error) {
		s, err := b.sessionFor(address, proxyURL, 60*time.Second)
		if err != nil {
			return false, err
		}

		headers := b.headerFor(address, "hub")
		req, err := NewPOSTForm(b.apiHub+"/api/auth/callback/credentials", headers, values)
		if err != nil {
			return false, err
		}

		client := *s.Client
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}

		_, _, err = DoNoBody(ctx, &client, req)
		if err != nil {
			return false, err
		}

		u, _ := url.Parse(b.apiHub + "/")
		for _, c := range s.Jar.Cookies(u) {
			if strings.Contains(c.Name, "session-token") {
				return true, nil
			}
		}
		return false, errors.New("missing session-token cookie")
	})
	if err != nil {
		b.Logf("Status  : Login Failed - %v", err)
		return false, nil
	}
	if ok {
		b.Logf("Status  : Login Success")
		return true, nil
	}
	b.Logf("Status  : Login Failed")
	return false, nil
}

type loyaltyAccountResponse struct {
	Data []struct {
		Amount Int64 `json:"amount"`
	} `json:"data"`
}

func (b *Bot) fetchPoints(ctx context.Context, address, proxyURL string) (int, error) {
	return Retry(ctx, 5, 5*time.Second, func() (int, error) {
		s, err := b.sessionFor(address, proxyURL, 60*time.Second)
		if err != nil {
			return 0, err
		}

		headers := b.headerFor(address, "hub")
		u, err := url.Parse(b.apiHub + "/api/loyalty/accounts")
		if err != nil {
			return 0, err
		}
		q := u.Query()
		q.Set("websiteId", b.webID)
		q.Set("organizationId", b.orgID)
		q.Set("walletAddress", address)
		u.RawQuery = q.Encode()

		req, err := NewGET(u.String(), headers)
		if err != nil {
			return 0, err
		}
		out, _, _, err := DoJSON[loyaltyAccountResponse](ctx, s.Client, req)
		if err != nil {
			return 0, err
		}
		if len(out.Data) == 0 {
			return 0, nil
		}
		return int(out.Data[0].Amount), nil
	})
}

type checkinError struct {
	Message string `json:"message"`
}

func (b *Bot) checkIn(ctx context.Context, address, proxyURL string) (bool, error) {
	s, err := b.sessionFor(address, proxyURL, 60*time.Second)
	if err != nil {
		return false, err
	}

	headers := b.headerFor(address, "hub")
	req, err := NewPOSTJSON(b.apiHub+"/api/loyalty/rules/"+b.rulesID+"/complete", headers, map[string]any{})
	if err != nil {
		return false, err
	}

	req = req.WithContext(ctx)
	resp, err := s.Client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	if resp.StatusCode == 400 {
		var msg checkinError
		_ = json.Unmarshal(body, &msg)
		if msg.Message != "" {
			b.Logf("Check-In: %s", msg.Message)
			return false, nil
		}
		return false, nil
	}
	if resp.StatusCode >= 400 {
		return false, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return true, nil
}

type Task struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (b *Bot) doTestnetTask(ctx context.Context, address, proxyURL string) error {
	tasks, err := b.listTasks(ctx, address, proxyURL)
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		return errors.New("no tasks returned")
	}
	task := tasks[b.rng.Intn(len(tasks))]
	b.Logf("   Task    : %s", task.Description)

	reqID, err := b.sendRequest(ctx, address, proxyURL, task.Name)
	if err != nil {
		return err
	}
	b.Logf("   Submit  : Success")
	b.Logf("   Task Id : %s", reqID)

	done := false
	for i := 0; i < 10; i++ {
		time.Sleep(3 * time.Second)
		status, err := b.requestStatus(ctx, address, proxyURL, reqID)
		if err != nil {
			continue
		}
		if status == "done" {
			done = true
			b.Logf("   Status  : Done")
			break
		}
		b.Logf("   Status  : %s (%d/%d)", status, i+1, 10)
	}

	if !done {
		b.Logf("   Status  : Cannot Save Feedback")
		return nil
	}

	msg, fbID, err := b.requestFeedback(ctx, address, proxyURL, reqID)
	if err != nil {
		return nil
	}
	if msg != "" || fbID != "" {
		b.Logf("   Feedback: %s - Id: %s", msg, fbID)
	}
	return nil
}

func (b *Bot) listTasks(ctx context.Context, address, proxyURL string) ([]Task, error) {
	return Retry(ctx, 5, 5*time.Second, func() ([]Task, error) {
		s, err := b.sessionFor(address, proxyURL, 60*time.Second)
		if err != nil {
			return nil, err
		}
		headers := b.headerFor(address, "testnet")
		req, err := NewGET(b.apiTestnet+"/api/v1/list_tasks", headers)
		if err != nil {
			return nil, err
		}
		out, _, _, err := DoJSON[[]Task](ctx, s.Client, req)
		if err != nil {
			return nil, err
		}
		return out, nil
	})
}

type sendRequestResponse struct {
	ID string `json:"id"`
}

func (b *Bot) sendRequest(ctx context.Context, address, proxyURL, taskName string) (string, error) {
	return Retry(ctx, 5, 5*time.Second, func() (string, error) {
		s, err := b.sessionFor(address, proxyURL, 60*time.Second)
		if err != nil {
			return "", err
		}
		headers := b.headerFor(address, "testnet")
		req, err := NewPOSTJSON(b.apiTestnet+"/api/v1/send_request", headers, map[string]string{"task": taskName})
		if err != nil {
			return "", err
		}
		out, _, _, err := DoJSON[sendRequestResponse](ctx, s.Client, req)
		if err != nil {
			return "", err
		}
		if out.ID == "" {
			return "", errors.New("missing id in response")
		}
		return out.ID, nil
	})
}

type requestStatusResponse struct {
	Status string `json:"status"`
}

func (b *Bot) requestStatus(ctx context.Context, address, proxyURL, reqID string) (string, error) {
	return Retry(ctx, 5, 5*time.Second, func() (string, error) {
		s, err := b.sessionFor(address, proxyURL, 60*time.Second)
		if err != nil {
			return "", err
		}
		headers := b.headerFor(address, "testnet")
		u, err := url.Parse(b.apiTestnet + "/api/v1/request_status")
		if err != nil {
			return "", err
		}
		q := u.Query()
		q.Set("id", reqID)
		u.RawQuery = q.Encode()

		req, err := NewGET(u.String(), headers)
		if err != nil {
			return "", err
		}
		out, _, _, err := DoJSON[requestStatusResponse](ctx, s.Client, req)
		if err != nil {
			return "", err
		}
		return out.Status, nil
	})
}

type requestFeedbackResponse struct {
	Message string `json:"message"`
	ID      string `json:"id"`
}

func (b *Bot) requestFeedback(ctx context.Context, address, proxyURL, reqID string) (string, string, error) {
	type feedbackResult struct {
		Message string
		ID      string
	}

	res, err := Retry(ctx, 5, 5*time.Second, func() (feedbackResult, error) {
		s, err := b.sessionFor(address, proxyURL, 60*time.Second)
		if err != nil {
			return feedbackResult{}, err
		}
		headers := b.headerFor(address, "testnet")
		u, err := url.Parse(b.apiTestnet + "/api/v1/request_feedback")
		if err != nil {
			return feedbackResult{}, err
		}
		q := u.Query()
		q.Set("request_id", reqID)
		u.RawQuery = q.Encode()

		req, err := NewPOSTJSON(u.String(), headers, map[string]any{"score": 8, "wallet": address})
		if err != nil {
			return feedbackResult{}, err
		}
		out, _, _, err := DoJSON[requestFeedbackResponse](ctx, s.Client, req)
		if err != nil {
			return feedbackResult{}, err
		}
		return feedbackResult{Message: out.Message, ID: out.ID}, nil
	})
	if err != nil {
		return "", "", err
	}
	return res.Message, res.ID, nil
}
