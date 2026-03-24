package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	baseURL string
	secret  string
	http    *http.Client
}

type NodeRegistration struct {
	Name            string `json:"name"`
	BaseURL         string `json:"baseUrl"`
	CapacityMB      int    `json:"capacityMb"`
	UsedMemoryMB    int    `json:"usedMemoryMb"`
	ActivePlotCount int    `json:"activePlotCount"`
}

type Job struct {
	ID       string          `json:"id"`
	NodeName string          `json:"nodeName"`
	PlotID   string          `json:"plotId"`
	Type     string          `json:"type"`
	Payload  json.RawMessage `json:"payload"`
}

func New(baseURL string, secret string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		secret:  secret,
		http: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

func (c *Client) RegisterNode(ctx context.Context, payload NodeRegistration) error {
	return c.postJSON(ctx, "/api/v1/nodes/register", payload, nil)
}

func (c *Client) Heartbeat(ctx context.Context, payload map[string]any) error {
	return c.postJSON(ctx, "/api/v1/nodes/heartbeat", payload, nil)
}

func (c *Client) ClaimJob(ctx context.Context, nodeName string, leaseOwner string) (*Job, error) {
	var job Job
	statusCode, err := c.postJSONWithStatus(ctx, "/api/v1/jobs/claim", map[string]string{"nodeName": nodeName, "leaseOwner": leaseOwner}, &job)
	if err != nil {
		return nil, err
	}
	if statusCode == http.StatusNoContent {
		return nil, nil
	}
	return &job, nil
}

func (c *Client) CompleteJob(ctx context.Context, jobID string, success bool, result map[string]any, errMessage string) error {
	return c.postJSON(ctx, "/api/v1/jobs/"+jobID, map[string]any{"success": success, "result": result, "error": errMessage}, nil)
}

func (c *Client) MarkPlotReady(ctx context.Context, plotID string, payload map[string]any) error {
	return c.postJSON(ctx, "/api/v1/plots/"+plotID+"/instance/ready", payload, nil)
}

func (c *Client) ReportPlotProgress(ctx context.Context, plotID string, payload map[string]any) error {
	return c.postJSON(ctx, "/api/v1/plots/"+plotID+"/instance/progress", payload, nil)
}

func (c *Client) MarkPlotSaved(ctx context.Context, plotID string, payload map[string]any) error {
	return c.postJSON(ctx, "/api/v1/plots/"+plotID+"/instance/saved", payload, nil)
}

func (c *Client) MarkPlotStopped(ctx context.Context, plotID string) error {
	return c.postJSON(ctx, "/api/v1/plots/"+plotID+"/instance/stopped", map[string]any{}, nil)
}

func (c *Client) postJSON(ctx context.Context, path string, requestBody any, responseBody any) error {
	_, err := c.postJSONWithStatus(ctx, path, requestBody, responseBody)
	return err
}

func (c *Client) postJSONWithStatus(ctx context.Context, path string, requestBody any, responseBody any) (int, error) {
	encoded, err := json.Marshal(requestBody)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(encoded))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-DCS-Shared-Secret", c.secret)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
	}
	if responseBody != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(responseBody); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}
