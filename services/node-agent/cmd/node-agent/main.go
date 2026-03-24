package main

import (
	"encoding/base64"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"dynamiccodingservers/node-agent/internal/client"
	"dynamiccodingservers/node-agent/internal/config"
	"dynamiccodingservers/node-agent/internal/runtime"
)

type startPayload struct {
	PlotID       string `json:"plotId"`
	TemplateName string `json:"templateName"`
	SnapshotPath string `json:"snapshotPath"`
	Mode         string `json:"mode"`
	OwnerID      string `json:"ownerId"`
}

type savePayload struct {
	PlotID string `json:"plotId"`
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg := config.Load()
	if err := os.MkdirAll(cfg.WorkDir, 0o755); err != nil {
		logger.Error("create work dir", "error", err)
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	api := client.New(cfg.OrchestratorURL, cfg.SharedSecret)
	manager := runtime.NewManager(cfg, logger)
	leaseOwner := cfg.NodeName + "-worker"

	if err := api.RegisterNode(ctx, client.NodeRegistration{Name: cfg.NodeName, BaseURL: cfg.NodeAddr, CapacityMB: cfg.CapacityMB, UsedMemoryMB: manager.EstimatedMemoryMB(), ActivePlotCount: manager.ActiveCount()}); err != nil {
		logger.Error("register node", "error", err)
		os.Exit(1)
	}

	heartbeatTicker := time.NewTicker(cfg.HeartbeatEvery)
	claimTicker := time.NewTicker(cfg.ClaimEvery)
	defer heartbeatTicker.Stop()
	defer claimTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeatTicker.C:
			if err := api.Heartbeat(ctx, map[string]any{"name": cfg.NodeName, "usedMemoryMb": manager.EstimatedMemoryMB(), "activePlotCount": manager.ActiveCount()}); err != nil {
				logger.Error("heartbeat", "error", err)
			}
		case <-claimTicker.C:
			job, err := api.ClaimJob(ctx, cfg.NodeName, leaseOwner)
			if err != nil {
				logger.Error("claim job", "error", err)
				continue
			}
			if job == nil {
				continue
			}
			logger.Info("claimed job", "jobId", job.ID, "plotId", job.PlotID, "type", job.Type)
			if err := handleJob(ctx, logger, api, manager, cfg, job); err != nil {
				logger.Error("handle job", "jobId", job.ID, "plotId", job.PlotID, "error", err)
				if job.Type == "start_plot" {
					if markErr := api.MarkPlotStopped(ctx, job.PlotID); markErr != nil {
						logger.Error("reset failed start", "jobId", job.ID, "plotId", job.PlotID, "error", markErr)
					}
				} else if (job.Type == "save_plot" || job.Type == "stop_plot") && strings.Contains(strings.ToLower(err.Error()), "not running") {
					if markErr := api.MarkPlotStopped(ctx, job.PlotID); markErr != nil {
						logger.Error("reset stale transition", "jobId", job.ID, "plotId", job.PlotID, "error", markErr)
					}
				}
				_ = api.CompleteJob(ctx, job.ID, false, map[string]any{}, err.Error())
			}
		}
	}
}

func handleJob(ctx context.Context, logger *slog.Logger, api *client.Client, manager *runtime.Manager, cfg config.Config, job *client.Job) error {
	switch job.Type {
	case "start_plot":
		var payload startPayload
		if err := decodeJobPayload(job.Payload, &payload); err != nil {
			return err
		}
		logger.Info("starting plot", "plotId", payload.PlotID, "template", payload.TemplateName)
		serverName := "plot-" + payload.PlotID[:8]
		host, port, mockMode, err := manager.StartPlot(ctx, payload.PlotID, serverName, payload.TemplateName, payload.SnapshotPath, func(startupPhase string, startupMessage string) error {
			logger.Info("plot progress", "plotId", payload.PlotID, "startupPhase", startupPhase, "startupMessage", startupMessage)
			return api.ReportPlotProgress(ctx, payload.PlotID, map[string]any{"startupPhase": startupPhase, "startupMessage": startupMessage})
		})
		if err != nil {
			return err
		}
		if err := api.MarkPlotReady(ctx, payload.PlotID, map[string]any{"nodeName": cfg.NodeName, "serverName": serverName, "host": host, "port": port, "mockMode": mockMode}); err != nil {
			return err
		}
		logger.Info("plot ready", "plotId", payload.PlotID, "host", host, "port", port, "mockMode", mockMode)
		return api.CompleteJob(ctx, job.ID, true, map[string]any{"host": host, "port": port, "serverName": serverName}, "")
	case "save_plot":
		var payload savePayload
		if err := decodeJobPayload(job.Payload, &payload); err != nil {
			return err
		}
		logger.Info("saving plot", "plotId", payload.PlotID)
		snapshotPath, snapshotBytes, err := manager.SavePlot(payload.PlotID)
		if err != nil {
			return err
		}
		if err := api.MarkPlotSaved(ctx, payload.PlotID, map[string]any{"snapshotPath": snapshotPath, "snapshotBytes": snapshotBytes}); err != nil {
			return err
		}
		logger.Info("plot saved", "plotId", payload.PlotID, "snapshotPath", snapshotPath, "snapshotBytes", snapshotBytes)
		return api.CompleteJob(ctx, job.ID, true, map[string]any{"snapshotPath": snapshotPath, "snapshotBytes": snapshotBytes}, "")
	case "stop_plot":
		logger.Info("stopping plot", "plotId", job.PlotID)
		if err := manager.StopPlot(job.PlotID); err != nil {
			return err
		}
		if err := api.MarkPlotStopped(ctx, job.PlotID); err != nil {
			return err
		}
		logger.Info("plot stopped", "plotId", job.PlotID)
		return api.CompleteJob(ctx, job.ID, true, map[string]any{"stopped": true}, "")
	default:
		logger.Warn("unknown job type", "type", job.Type)
		return api.CompleteJob(ctx, job.ID, false, map[string]any{}, "unknown job type")
	}
}

func decodeJobPayload(raw json.RawMessage, target any) error {
	if err := json.Unmarshal(raw, target); err == nil {
		return nil
	}

	var encoded string
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return err
	}

	decodedBase64, err := base64.StdEncoding.DecodeString(encoded)
	if err == nil {
		return json.Unmarshal(decodedBase64, target)
	}

	return json.Unmarshal([]byte(encoded), target)
}
