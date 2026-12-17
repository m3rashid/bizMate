package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (r *runContext) sendWebhook(config map[string]interface{}) (map[string]interface{}, error) {
	rawURL := RenderTemplate(configString(config, "url"), r.payload)
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("webhook url must be a valid http(s) url")
	}
	// literal private targets are refused here; hostnames are checked in safeDialContext, which binds the resolved public IP
	if isPrivateHost(parsed.Hostname()) {
		return nil, errors.New("webhook host is not allowed")
	}

	body, err := json.Marshal(map[string]interface{}{
		"workflow": map[string]interface{}{"id": r.workflow.ID, "name": r.workflow.Name},
		"run_id":   r.run.ID,
		"trigger":  r.payload,
		"action":   config,
	})
	if err != nil {
		return nil, err
	}

	// transient network errors and 5xx/429 retry with backoff; the idempotency key lets receivers dedupe a repeated call
	var resp *http.Response
	err = retry(r.ctx, maxActionAttempts, func() error {
		req, err := http.NewRequestWithContext(r.ctx, http.MethodPost, rawURL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "BizMate-Workflow")
		req.Header.Set("X-BizMate-Workflow-ID", r.workflow.ID.String())
		req.Header.Set("X-BizMate-Idempotency-Key", r.run.ID.String()+":"+r.actionKey())

		attempt, err := httpClient.Do(req)
		if err != nil {
			return err
		}
		if attempt.StatusCode == 429 || attempt.StatusCode >= 500 {
			attempt.Body.Close()
			return fmt.Errorf("webhook returned status %d", attempt.StatusCode)
		}
		resp = attempt
		return nil
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}
	return map[string]interface{}{"status_code": resp.StatusCode}, nil
}

// actionKey identifies the action within its run for idempotency keys.
func (r *runContext) actionKey() string {
	if r.nodeID != "" {
		return r.nodeID
	}
	return fmt.Sprintf("%d", r.index)
}

func isPrivateHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return isPrivateAddress(ip)
}

func isPrivateAddress(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

// safeDialContext resolves the target and connects only to a public address, so DNS rebinding cannot redirect the dial.
func safeDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if isPrivateHost(host) {
		return nil, errors.New("webhook host is not allowed")
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var lastErr error
	for _, resolved := range addresses {
		if isPrivateAddress(resolved.IP) {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(resolved.IP.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("webhook host is not allowed")
}
