package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"dynamiccodingservers/orchestrator/internal/config"
	"dynamiccodingservers/orchestrator/internal/domain"
	"dynamiccodingservers/orchestrator/internal/store"
	"github.com/jackc/pgx/v5"
)

type Server struct {
	cfg    config.Config
	store  *store.Store
	logger *slog.Logger
	mux    *http.ServeMux
}

type plotStartPayload struct {
	PlotID       string `json:"plotId"`
	TemplateName string `json:"templateName"`
	SnapshotPath string `json:"snapshotPath"`
	Mode         string `json:"mode"`
	OwnerID      string `json:"ownerId"`
}

type plotSavePayload struct {
	PlotID string `json:"plotId"`
}

type plotProgressPayload struct {
	StartupPhase   string `json:"startupPhase"`
	StartupMessage string `json:"startupMessage"`
}

func New(cfg config.Config, dataStore *store.Store, logger *slog.Logger) *Server {
	srv := &Server{cfg: cfg, store: dataStore, logger: logger, mux: http.NewServeMux()}
	srv.routes()
	return srv
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) StartIdleScheduler(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				plots, err := s.store.QueueIdleSaves(ctx, s.cfg.IdleTimeout)
				if err != nil {
					s.logger.Error("queue idle saves", "error", err)
					continue
				}
				for _, plot := range plots {
					if plot.AssignedNode == "" {
						continue
					}
					s.logger.Info("plot save queued", "plotId", plot.ID, "node", plot.AssignedNode)
					_, err := s.store.EnqueueJob(ctx, plot.AssignedNode, plot.ID, domain.JobTypeSave, plotSavePayload{PlotID: plot.ID})
					if err != nil {
						s.logger.Error("enqueue save job", "plotId", plot.ID, "error", err)
					}
				}
			}
		}
	}()
}

func (s *Server) routes() {
	s.mux.HandleFunc("/healthz", s.handleHealth)
	s.mux.HandleFunc("/api/v1/plots", s.handlePlots)
	s.mux.HandleFunc("/api/v1/plots/", s.handlePlot)
	s.mux.HandleFunc("/api/v1/players/", s.handlePlayers)
	s.mux.HandleFunc("/api/v1/nodes/register", s.handleNodeRegister)
	s.mux.HandleFunc("/api/v1/nodes/heartbeat", s.handleNodeHeartbeat)
	s.mux.HandleFunc("/api/v1/nodes", s.handleNodes)
	s.mux.HandleFunc("/api/v1/jobs/claim", s.handleClaimJob)
	s.mux.HandleFunc("/api/v1/jobs/", s.handleJobCompletion)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handlePlots(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var req struct {
			OwnerID      string `json:"ownerId"`
			Name         string `json:"name"`
			TemplateName string `json:"templateName"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		if req.OwnerID == "" || req.Name == "" {
			writeError(w, http.StatusBadRequest, "ownerId and name are required")
			return
		}
		rank, err := s.store.GetRank(r.Context(), req.OwnerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		plots, err := s.store.ListPlotsByOwner(r.Context(), req.OwnerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if len(plots) >= rank.MaxPlots {
			writeError(w, http.StatusConflict, "rank plot limit reached")
			return
		}
		template := req.TemplateName
		if template == "" {
			template = s.cfg.DefaultTemplate
		}
		plot, err := s.store.CreatePlot(r.Context(), req.OwnerID, req.Name, template)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, plot)
	case http.MethodGet:
		ownerID := r.URL.Query().Get("ownerId")
		if ownerID == "" {
			writeError(w, http.StatusBadRequest, "ownerId is required")
			return
		}
		plots, err := s.store.ListPlotsByOwner(r.Context(), ownerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, plots)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handlePlot(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/v1/plots/")
	parts := strings.Split(trimmed, "/")
	if len(parts) == 0 || parts[0] == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	plotID := parts[0]
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			plot, err := s.store.GetPlot(r.Context(), plotID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					writeError(w, http.StatusNotFound, "plot not found")
					return
				}
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			addons, _ := s.store.ListPlotAddons(r.Context(), plotID)
			members, _ := s.store.ListPlotMembers(r.Context(), plotID)
			writeJSON(w, http.StatusOK, map[string]any{"plot": plot, "addons": addons, "members": members})
		case http.MethodDelete:
			s.handlePlotDelete(w, r, plotID)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
		return
	}

	action := parts[1]
	switch action {
	case "start":
		s.handlePlotStart(w, r, plotID)
	case "stop":
		s.handlePlotStop(w, r, plotID)
	case "mode":
		s.handlePlotMode(w, r, plotID)
	case "whitelist":
		s.handlePlotWhitelist(w, r, plotID)
	case "members":
		s.handlePlotMembers(w, r, plotID)
	case "addons":
		s.handlePlotAddons(w, r, plotID)
	case "activity":
		s.handlePlotActivity(w, r, plotID)
	case "access":
		s.handlePlotAccess(w, r, plotID)
	case "instance":
		s.handlePlotInstance(w, r, plotID, parts[2:])
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (s *Server) handlePlotStart(w http.ResponseWriter, r *http.Request, plotID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	s.logger.Info("plot start requested", "plotId", plotID)
	plot, err := s.store.GetPlot(r.Context(), plotID)
	if err != nil {
		s.logger.Warn("plot start failed", "plotId", plotID, "reason", "plot not found", "error", err)
		writeError(w, http.StatusNotFound, "plot not found")
		return
	}
	if plot.RuntimeState == domain.PlotStateReady || plot.RuntimeState == domain.PlotStateActive || plot.RuntimeState == domain.PlotStateIdle {
		if runtimeReachable(plot.ServerHost, plot.ServerPort) {
		s.logger.Info("plot start reused existing runtime", "plotId", plotID, "serverName", plot.ServerName, "host", plot.ServerHost, "port", plot.ServerPort)
		writeJSON(w, http.StatusAccepted, map[string]any{
			"status":     "already-running",
			"serverName": plot.ServerName,
			"host":       plot.ServerHost,
			"port":       plot.ServerPort,
		})
		return
		}
		s.logger.Warn("plot runtime was marked active but is unreachable, resetting", "plotId", plotID, "serverName", plot.ServerName, "host", plot.ServerHost, "port", plot.ServerPort, "state", plot.RuntimeState)
		if err := s.store.MarkPlotStopped(r.Context(), plot.ID); err != nil {
			s.logger.Error("plot start reset failed", "plotId", plotID, "error", err)
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		plot.RuntimeState = domain.PlotStateCold
		plot.AssignedNode = ""
		plot.ServerName = ""
		plot.ServerHost = ""
		plot.ServerPort = 0
	}
	if plot.RuntimeState == domain.PlotStateStarting || plot.RuntimeState == domain.PlotStateSaving || plot.RuntimeState == domain.PlotStateStopping || plot.RuntimeState == domain.PlotStateDeleting {
		s.logger.Warn("plot start rejected", "plotId", plotID, "state", plot.RuntimeState, "reason", "plot busy")
		writeError(w, http.StatusConflict, "plot is busy")
		return
	}
	startupPhase := domain.PlotStartupPhaseRestoring
	startupMessage := "Restoring saved plot files"
	if plot.SnapshotPath == "" {
		startupPhase = domain.PlotStartupPhaseCreating
		startupMessage = "Creating plot server for first boot"
	}
	rank, err := s.store.GetRank(r.Context(), plot.OwnerID)
	if err != nil {
		s.logger.Error("plot start failed", "plotId", plotID, "ownerId", plot.OwnerID, "stage", "load rank", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	runningCount, err := s.store.CountRunningPlotsByOwner(r.Context(), plot.OwnerID)
	if err != nil {
		s.logger.Error("plot start failed", "plotId", plotID, "ownerId", plot.OwnerID, "stage", "count running plots", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if runningCount >= rank.MaxConcurrentPlots {
		s.logger.Warn("plot start rejected", "plotId", plotID, "ownerId", plot.OwnerID, "runningCount", runningCount, "maxConcurrentPlots", rank.MaxConcurrentPlots, "reason", "concurrent limit reached")
		writeError(w, http.StatusConflict, "concurrent running plot limit reached")
		return
	}
	node, err := s.store.SelectNodeForPlot(r.Context())
	if err != nil {
		s.logger.Warn("plot start rejected", "plotId", plotID, "reason", "no healthy nodes", "error", err)
		writeError(w, http.StatusConflict, "no healthy nodes available")
		return
	}
	serverName := fmt.Sprintf("plot-%s", plot.ID[:8])
	if err := s.store.BeginPlotStart(r.Context(), plot.ID, node.Name, serverName, startupPhase, startupMessage); err != nil {
		s.logger.Warn("plot start rejected", "plotId", plotID, "node", node.Name, "serverName", serverName, "reason", "begin start failed", "error", err)
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	s.logger.Info("plot start queued", "plotId", plot.ID, "ownerId", plot.OwnerID, "node", node.Name, "serverName", serverName, "template", plot.TemplateName, "startupPhase", startupPhase)
	_, err = s.store.EnqueueJob(r.Context(), node.Name, plot.ID, domain.JobTypeStart, plotStartPayload{
		PlotID:       plot.ID,
		TemplateName: plot.TemplateName,
		SnapshotPath: plot.SnapshotPath,
		Mode:         string(plot.Mode),
		OwnerID:      plot.OwnerID,
	})
	if err != nil {
		s.logger.Error("plot start enqueue failed", "plotId", plot.ID, "node", node.Name, "serverName", serverName, "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "starting", "node": node.Name, "serverName": serverName})
}

func (s *Server) handlePlotDelete(w http.ResponseWriter, r *http.Request, plotID string) {
	plot, err := s.store.GetPlot(r.Context(), plotID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "plot not found")
			return
		}
		s.logger.Error("plot delete failed", "plotId", plotID, "stage", "load plot", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.logger.Info("plot delete requested", "plotId", plot.ID, "ownerId", plot.OwnerID, "state", plot.RuntimeState)
	if plot.RuntimeState == domain.PlotStateStarting || plot.RuntimeState == domain.PlotStateReady || plot.RuntimeState == domain.PlotStateActive || plot.RuntimeState == domain.PlotStateIdle || plot.RuntimeState == domain.PlotStateSaving || plot.RuntimeState == domain.PlotStateStopping {
		s.logger.Warn("plot delete rejected", "plotId", plot.ID, "state", plot.RuntimeState, "reason", "plot must be stopped first")
		writeError(w, http.StatusConflict, "plot must be stopped before it can be deleted")
		return
	}
	if err := s.store.DeletePlot(r.Context(), plotID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "plot not found")
			return
		}
		s.logger.Error("plot delete failed", "plotId", plotID, "stage", "delete plot", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.logger.Info("plot deleted", "plotId", plot.ID, "ownerId", plot.OwnerID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handlePlotStop(w http.ResponseWriter, r *http.Request, plotID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	plot, err := s.store.GetPlot(r.Context(), plotID)
	if err != nil {
		writeError(w, http.StatusNotFound, "plot not found")
		return
	}
	if plot.AssignedNode == "" {
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "already stopped"})
		return
	}
	_, err = s.store.EnqueueJob(r.Context(), plot.AssignedNode, plot.ID, domain.JobTypeStop, map[string]string{"plotId": plot.ID})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "stopping"})
}

func (s *Server) handlePlotMode(w http.ResponseWriter, r *http.Request, plotID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Mode domain.PlotMode `json:"mode"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Mode != domain.PlotModePlay && req.Mode != domain.PlotModeDev && req.Mode != domain.PlotModeBuild {
		writeError(w, http.StatusBadRequest, "invalid plot mode")
		return
	}
	if err := s.store.SetPlotMode(r.Context(), plotID, req.Mode); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handlePlotWhitelist(w http.ResponseWriter, r *http.Request, plotID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Enabled bool `json:"enabled"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.store.SetWhitelist(r.Context(), plotID, req.Enabled); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handlePlotMembers(w http.ResponseWriter, r *http.Request, plotID string) {
	switch r.Method {
	case http.MethodGet:
		members, err := s.store.ListPlotMembers(r.Context(), plotID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, members)
	case http.MethodPost:
		var req struct {
			PlayerID string          `json:"playerId"`
			Role     domain.PlotRole `json:"role"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		if req.PlayerID == "" {
			writeError(w, http.StatusBadRequest, "playerId is required")
			return
		}
		if err := s.store.UpsertPlotMember(r.Context(), plotID, req.PlayerID, req.Role); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"status": "added"})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handlePlotAddons(w http.ResponseWriter, r *http.Request, plotID string) {
	switch r.Method {
	case http.MethodGet:
		addons, err := s.store.ListPlotAddons(r.Context(), plotID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, addons)
	case http.MethodPost:
		var req struct {
			PlayerID string `json:"playerId"`
			AddonID  string `json:"addonId"`
			Quantity int    `json:"quantity"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		if req.Quantity <= 0 {
			req.Quantity = 1
		}
		if err := s.store.AssignAddonToPlot(r.Context(), plotID, req.PlayerID, req.AddonID, req.Quantity); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"status": "assigned"})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handlePlotActivity(w http.ResponseWriter, r *http.Request, plotID string) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct{ PlayerCount int `json:"playerCount"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.store.UpdatePlotActivity(r.Context(), plotID, req.PlayerCount); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handlePlotAccess(w http.ResponseWriter, r *http.Request, plotID string) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	playerID := r.URL.Query().Get("playerId")
	if playerID == "" {
		writeError(w, http.StatusBadRequest, "playerId is required")
		return
	}
	allowed, canDev, err := s.store.GetPlotAccess(r.Context(), plotID, playerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"allowed": allowed, "devAccess": canDev})
}

func (s *Server) handlePlotInstance(w http.ResponseWriter, r *http.Request, plotID string, parts []string) {
	if len(parts) == 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	action := parts[0]
	switch action {
	case "progress":
		if !s.requireSharedSecret(w, r, s.cfg.NodeSharedSecret) {
			return
		}
		var req plotProgressPayload
		if !decodeJSON(w, r, &req) {
			return
		}
		s.logger.Info("plot progress callback received", "plotId", plotID, "startupPhase", req.StartupPhase, "startupMessage", req.StartupMessage)
		if err := s.store.UpdatePlotStartupProgress(r.Context(), plotID, req.StartupPhase, req.StartupMessage); err != nil {
			s.logger.Error("plot progress callback failed", "plotId", plotID, "error", err)
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
	case "ready":
		if !s.requireSharedSecret(w, r, s.cfg.NodeSharedSecret) {
			return
		}
		var req struct {
			NodeName   string `json:"nodeName"`
			ServerName string `json:"serverName"`
			Host       string `json:"host"`
			Port       int    `json:"port"`
			MockMode   bool   `json:"mockMode"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		s.logger.Info("plot ready callback received", "plotId", plotID, "node", req.NodeName, "serverName", req.ServerName, "host", req.Host, "port", req.Port, "mockMode", req.MockMode)
		if err := s.store.MarkPlotReady(r.Context(), plotID, req.NodeName, req.ServerName, req.Host, req.Port); err != nil {
			s.logger.Error("plot ready callback failed", "plotId", plotID, "error", err)
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	case "saved":
		if !s.requireSharedSecret(w, r, s.cfg.NodeSharedSecret) {
			return
		}
		var req struct {
			SnapshotPath  string `json:"snapshotPath"`
			SnapshotBytes int64  `json:"snapshotBytes"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		if req.SnapshotPath == "" {
			req.SnapshotPath = filepath.Join(s.cfg.DataDir, "snapshots", plotID+".zip")
		}
		s.logger.Info("plot saved callback received", "plotId", plotID, "snapshotPath", req.SnapshotPath, "snapshotBytes", req.SnapshotBytes)
		if err := s.store.MarkPlotStored(r.Context(), plotID, req.SnapshotPath, req.SnapshotBytes); err != nil {
			s.logger.Error("plot saved callback failed", "plotId", plotID, "error", err)
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "stored"})
	case "stopped":
		if !s.requireSharedSecret(w, r, s.cfg.NodeSharedSecret) {
			return
		}
		s.logger.Info("plot stopped callback received", "plotId", plotID)
		if err := s.store.MarkPlotStopped(r.Context(), plotID); err != nil {
			s.logger.Error("plot stopped callback failed", "plotId", plotID, "error", err)
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "stopped"})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (s *Server) handlePlayers(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/v1/players/")
	parts := strings.Split(trimmed, "/")
	if len(parts) == 0 || parts[0] == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	playerID := parts[0]
	if len(parts) == 1 {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		rank, err := s.store.GetRank(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		addons, err := s.store.ListAddonBalances(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rank": rank, "addons": addons})
		return
	}
	action := parts[1]
	switch action {
	case "rank":
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			RankID             string `json:"rankId"`
			MaxPlots           int    `json:"maxPlots"`
			MaxConcurrentPlots int    `json:"maxConcurrentPlots"`
			MaxDimensions      int    `json:"maxDimensions"`
			PlotSizeTier       string `json:"plotSizeTier"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		if req.RankID == "" {
			req.RankID = "default"
		}
		if req.MaxPlots <= 0 {
			req.MaxPlots = 1
		}
		if req.MaxConcurrentPlots <= 0 {
			req.MaxConcurrentPlots = 1
		}
		if req.MaxDimensions <= 0 {
			req.MaxDimensions = 2
		}
		if req.PlotSizeTier == "" {
			req.PlotSizeTier = "small"
		}
		if err := s.store.UpsertRank(r.Context(), domain.RankEntitlement{PlayerID: playerID, RankID: req.RankID, MaxPlots: req.MaxPlots, MaxConcurrentPlots: req.MaxConcurrentPlots, MaxDimensions: req.MaxDimensions, PlotSizeTier: req.PlotSizeTier}); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
	case "addons":
		if len(parts) < 3 || parts[2] != "grant" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			AddonID    string `json:"addonId"`
			OwnedCount int    `json:"ownedCount"`
			UsedCount  int    `json:"usedCount"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		if req.OwnedCount < 0 {
			req.OwnedCount = 0
		}
		if req.UsedCount < 0 {
			req.UsedCount = 0
		}
		if err := s.store.UpsertAddonBalance(r.Context(), domain.AddonBalance{PlayerID: playerID, AddonID: req.AddonID, OwnedCount: req.OwnedCount, UsedCount: req.UsedCount}); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (s *Server) handleNodeRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !s.requireSharedSecret(w, r, s.cfg.NodeSharedSecret) {
		return
	}
	var node domain.Node
	if !decodeJSON(w, r, &node) {
		return
	}
	if node.Name == "" || node.BaseURL == "" {
		writeError(w, http.StatusBadRequest, "name and baseUrl are required")
		return
	}
	if err := s.store.RegisterNode(r.Context(), node); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "registered"})
}

func (s *Server) handleNodeHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !s.requireSharedSecret(w, r, s.cfg.NodeSharedSecret) {
		return
	}
	var req struct {
		Name            string `json:"name"`
		UsedMemoryMB    int    `json:"usedMemoryMb"`
		ActivePlotCount int    `json:"activePlotCount"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.store.HeartbeatNode(r.Context(), req.Name, req.UsedMemoryMB, req.ActivePlotCount); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	nodes, err := s.store.ListNodes(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, nodes)
}

func (s *Server) handleClaimJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !s.requireSharedSecret(w, r, s.cfg.NodeSharedSecret) {
		return
	}
	var req struct {
		NodeName   string `json:"nodeName"`
		LeaseOwner string `json:"leaseOwner"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	job, err := s.store.ClaimNextJob(r.Context(), req.NodeName, req.LeaseOwner)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.logger.Error("job claim failed", "node", req.NodeName, "leaseOwner", req.LeaseOwner, "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.logger.Info("job claimed", "jobId", job.ID, "plotId", job.PlotID, "type", job.Type, "node", req.NodeName, "leaseOwner", req.LeaseOwner)
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleJobCompletion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !s.requireSharedSecret(w, r, s.cfg.NodeSharedSecret) {
		return
	}
	jobID := strings.TrimPrefix(r.URL.Path, "/api/v1/jobs/")
	if jobID == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var req struct {
		Success bool           `json:"success"`
		Result  map[string]any `json:"result"`
		Error   string         `json:"error"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	s.logger.Info("job completion received", "jobId", jobID, "success", req.Success, "error", req.Error)
	if err := s.store.CompleteJob(r.Context(), jobID, req.Success, req.Result, req.Error); err != nil {
		s.logger.Error("job completion failed", "jobId", jobID, "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) requireSharedSecret(w http.ResponseWriter, r *http.Request, expected string) bool {
	provided := r.Header.Get("X-DCS-Shared-Secret")
	if expected == "" || provided != expected {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return false
	}
	return true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func writeError(w http.ResponseWriter, statusCode int, message string) {
	writeJSON(w, statusCode, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func runtimeReachable(host string, port int) bool {
	if strings.TrimSpace(host) == "" || port <= 0 {
		return false
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)), 1500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
