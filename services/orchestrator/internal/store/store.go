package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"dynamiccodingservers/orchestrator/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

type StartupRecoveryResult struct {
	FailedJobs int64
	ResetPlots int64
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	if err := ensureDatabaseExists(ctx, databaseURL); err != nil {
		return nil, err
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("create pg pool: %w", err)
	}
	store := &Store{pool: pool}
	if err := store.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) RecoverInterruptedOperations(ctx context.Context) (StartupRecoveryResult, error) {
	return withTxValue(ctx, s.pool, func(tx pgx.Tx) (StartupRecoveryResult, error) {
		var result StartupRecoveryResult

		jobsTag, err := tx.Exec(ctx, `
UPDATE jobs
SET status = $1,
    lease_owner = '',
    leased_at = NULL,
    error_message = CASE
        WHEN error_message = '' THEN 'job reset during orchestrator startup recovery'
        ELSE error_message
    END,
    updated_at = NOW()
WHERE status IN ($2, $3)
`, domain.JobStatusFailed, domain.JobStatusPending, domain.JobStatusClaimed)
		if err != nil {
			return StartupRecoveryResult{}, err
		}
		result.FailedJobs = jobsTag.RowsAffected()

		plotsTag, err := tx.Exec(ctx, `
UPDATE plots
SET runtime_state = CASE
        WHEN runtime_state = $1 AND snapshot_path <> '' THEN $2
        ELSE $3
    END,
	startup_phase = '',
	startup_message = '',
    assigned_node = '',
    server_name = '',
    server_host = '',
    server_port = 0,
    active_player_count = 0,
    updated_at = NOW()
WHERE runtime_state IN ($1, $4, $5)
`, domain.PlotStateSaving, domain.PlotStateStored, domain.PlotStateCold, domain.PlotStateStarting, domain.PlotStateStopping)
		if err != nil {
			return StartupRecoveryResult{}, err
		}
		result.ResetPlots = plotsTag.RowsAffected()

		return result, nil
	})
}

func ensureDatabaseExists(ctx context.Context, databaseURL string) error {
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return fmt.Errorf("parse database config: %w", err)
	}

	targetDatabase := poolConfig.ConnConfig.Database
	if targetDatabase == "" {
		return fmt.Errorf("database name is required in connection string")
	}

	maintenanceDatabase := "postgres"
	if strings.EqualFold(targetDatabase, maintenanceDatabase) {
		maintenanceDatabase = "template1"
	}

	adminConfig := poolConfig.Copy()
	adminConfig.ConnConfig.Database = maintenanceDatabase
	adminPool, err := pgxpool.NewWithConfig(ctx, adminConfig)
	if err != nil {
		return fmt.Errorf("connect to maintenance database: %w", err)
	}
	defer adminPool.Close()

	var exists bool
	if err := adminPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)`, targetDatabase).Scan(&exists); err != nil {
		return fmt.Errorf("check target database existence: %w", err)
	}
	if exists {
		return nil
	}

	quotedDatabase := `"` + strings.ReplaceAll(targetDatabase, `"`, `""`) + `"`
	if _, err := adminPool.Exec(ctx, `CREATE DATABASE `+quotedDatabase); err != nil {
		return fmt.Errorf("create database %s: %w", targetDatabase, err)
	}

	return nil
}

func (s *Store) migrate(ctx context.Context) error {
	const ddl = `
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS plots (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id TEXT NOT NULL,
  name TEXT NOT NULL,
  template_name TEXT NOT NULL,
  mode TEXT NOT NULL,
  runtime_state TEXT NOT NULL,
	startup_phase TEXT NOT NULL DEFAULT '',
	startup_message TEXT NOT NULL DEFAULT '',
  whitelist_enabled BOOLEAN NOT NULL DEFAULT FALSE,
  assigned_node TEXT NOT NULL DEFAULT '',
  server_name TEXT NOT NULL DEFAULT '',
  server_host TEXT NOT NULL DEFAULT '',
  server_port INTEGER NOT NULL DEFAULT 0,
  snapshot_path TEXT NOT NULL DEFAULT '',
  snapshot_bytes BIGINT NOT NULL DEFAULT 0,
  active_player_count INTEGER NOT NULL DEFAULT 0,
  last_player_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  last_empty_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS plot_members (
  plot_id UUID NOT NULL REFERENCES plots(id) ON DELETE CASCADE,
  player_id TEXT NOT NULL,
  role TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (plot_id, player_id, role)
);

CREATE TABLE IF NOT EXISTS nodes (
  name TEXT PRIMARY KEY,
  base_url TEXT NOT NULL,
  capacity_mb INTEGER NOT NULL,
  used_memory_mb INTEGER NOT NULL DEFAULT 0,
  active_plot_count INTEGER NOT NULL DEFAULT 0,
  last_heartbeat TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS jobs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  node_name TEXT NOT NULL REFERENCES nodes(name) ON DELETE CASCADE,
  plot_id UUID NOT NULL REFERENCES plots(id) ON DELETE CASCADE,
  job_type TEXT NOT NULL,
  status TEXT NOT NULL,
  payload JSONB NOT NULL,
  lease_owner TEXT NOT NULL DEFAULT '',
  leased_at TIMESTAMPTZ,
  result JSONB,
  error_message TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_jobs_node_status_created ON jobs(node_name, status, created_at);
CREATE INDEX IF NOT EXISTS idx_plots_owner ON plots(owner_id);

ALTER TABLE plots ADD COLUMN IF NOT EXISTS startup_phase TEXT NOT NULL DEFAULT '';
ALTER TABLE plots ADD COLUMN IF NOT EXISTS startup_message TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS player_ranks (
  player_id TEXT PRIMARY KEY,
  rank_id TEXT NOT NULL,
  max_plots INTEGER NOT NULL DEFAULT 1,
  max_concurrent_plots INTEGER NOT NULL DEFAULT 1,
  max_dimensions INTEGER NOT NULL DEFAULT 2,
  plot_size_tier TEXT NOT NULL DEFAULT 'small',
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS player_addons (
  player_id TEXT NOT NULL,
  addon_id TEXT NOT NULL,
  owned_count INTEGER NOT NULL DEFAULT 0,
  used_count INTEGER NOT NULL DEFAULT 0,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (player_id, addon_id)
);

CREATE TABLE IF NOT EXISTS plot_addons (
  plot_id UUID NOT NULL REFERENCES plots(id) ON DELETE CASCADE,
  addon_id TEXT NOT NULL,
  quantity INTEGER NOT NULL DEFAULT 1,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (plot_id, addon_id)
);
`
	_, err := s.pool.Exec(ctx, ddl)
	return err
}

func (s *Store) CreatePlot(ctx context.Context, ownerID string, name string, templateName string) (domain.Plot, error) {
	var plot domain.Plot
	query := `
INSERT INTO plots (owner_id, name, template_name, mode, runtime_state)
VALUES ($1, $2, $3, $4, $5)
RETURNING id::text, owner_id, name, template_name, mode, runtime_state, startup_phase, startup_message, whitelist_enabled, assigned_node, server_name, server_host, server_port, snapshot_path, snapshot_bytes, active_player_count, last_player_at, last_empty_at, created_at, updated_at
`
	row := s.pool.QueryRow(ctx, query, ownerID, name, templateName, domain.PlotModePlay, domain.PlotStateCold)
	if err := scanPlot(row, &plot); err != nil {
		return domain.Plot{}, err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO plot_members (plot_id, player_id, role) VALUES ($1::uuid, $2, $3) ON CONFLICT DO NOTHING`, plot.ID, ownerID, domain.PlotRoleOwner)
	return plot, err
}

func (s *Store) ListPlotsByOwner(ctx context.Context, ownerID string) ([]domain.Plot, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, owner_id, name, template_name, mode, runtime_state, startup_phase, startup_message, whitelist_enabled, assigned_node, server_name, server_host, server_port, snapshot_path, snapshot_bytes, active_player_count, last_player_at, last_empty_at, created_at, updated_at FROM plots WHERE owner_id = $1 ORDER BY created_at`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return readPlots(rows)
}

func (s *Store) CountRunningPlotsByOwner(ctx context.Context, ownerID string) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM plots WHERE owner_id = $1 AND runtime_state IN ($2, $3, $4)`, ownerID, domain.PlotStateStarting, domain.PlotStateReady, domain.PlotStateActive).Scan(&count)
	return count, err
}

func (s *Store) GetPlot(ctx context.Context, plotID string) (domain.Plot, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, owner_id, name, template_name, mode, runtime_state, startup_phase, startup_message, whitelist_enabled, assigned_node, server_name, server_host, server_port, snapshot_path, snapshot_bytes, active_player_count, last_player_at, last_empty_at, created_at, updated_at FROM plots WHERE id = $1::uuid`, plotID)
	if err != nil {
		return domain.Plot{}, err
	}
	defer rows.Close()
	plots, err := readPlots(rows)
	if err != nil {
		return domain.Plot{}, err
	}
	if len(plots) == 0 {
		return domain.Plot{}, pgx.ErrNoRows
	}
	return plots[0], nil
}

func (s *Store) DeletePlot(ctx context.Context, plotID string) error {
	commandTag, err := s.pool.Exec(ctx, `DELETE FROM plots WHERE id = $1::uuid`, plotID)
	if err != nil {
		return err
	}
	if commandTag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *Store) SetPlotMode(ctx context.Context, plotID string, mode domain.PlotMode) error {
	_, err := s.pool.Exec(ctx, `UPDATE plots SET mode = $2, updated_at = NOW() WHERE id = $1::uuid`, plotID, mode)
	return err
}

func (s *Store) SetWhitelist(ctx context.Context, plotID string, enabled bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE plots SET whitelist_enabled = $2, updated_at = NOW() WHERE id = $1::uuid`, plotID, enabled)
	return err
}

func (s *Store) UpsertPlotMember(ctx context.Context, plotID string, playerID string, role domain.PlotRole) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO plot_members (plot_id, player_id, role) VALUES ($1::uuid, $2, $3) ON CONFLICT (plot_id, player_id, role) DO NOTHING`, plotID, playerID, role)
	return err
}

func (s *Store) ListPlotMembers(ctx context.Context, plotID string) ([]domain.PlotMember, error) {
	rows, err := s.pool.Query(ctx, `SELECT plot_id::text, player_id, role, created_at FROM plot_members WHERE plot_id = $1::uuid ORDER BY created_at`, plotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var members []domain.PlotMember
	for rows.Next() {
		var member domain.PlotMember
		if err := rows.Scan(&member.PlotID, &member.PlayerID, &member.Role, &member.CreatedAt); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

func (s *Store) UpsertRank(ctx context.Context, rank domain.RankEntitlement) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO player_ranks (player_id, rank_id, max_plots, max_concurrent_plots, max_dimensions, plot_size_tier, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, NOW())
ON CONFLICT (player_id) DO UPDATE SET rank_id = EXCLUDED.rank_id, max_plots = EXCLUDED.max_plots, max_concurrent_plots = EXCLUDED.max_concurrent_plots, max_dimensions = EXCLUDED.max_dimensions, plot_size_tier = EXCLUDED.plot_size_tier, updated_at = NOW()
`, rank.PlayerID, rank.RankID, rank.MaxPlots, rank.MaxConcurrentPlots, rank.MaxDimensions, rank.PlotSizeTier)
	return err
}

func (s *Store) GetRank(ctx context.Context, playerID string) (domain.RankEntitlement, error) {
	var rank domain.RankEntitlement
	row := s.pool.QueryRow(ctx, `SELECT player_id, rank_id, max_plots, max_concurrent_plots, max_dimensions, plot_size_tier, updated_at FROM player_ranks WHERE player_id = $1`, playerID)
	if err := row.Scan(&rank.PlayerID, &rank.RankID, &rank.MaxPlots, &rank.MaxConcurrentPlots, &rank.MaxDimensions, &rank.PlotSizeTier, &rank.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.RankEntitlement{PlayerID: playerID, RankID: "default", MaxPlots: 1, MaxConcurrentPlots: 1, MaxDimensions: 2, PlotSizeTier: "small"}, nil
		}
		return domain.RankEntitlement{}, err
	}
	return rank, nil
}

func (s *Store) UpsertAddonBalance(ctx context.Context, addon domain.AddonBalance) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO player_addons (player_id, addon_id, owned_count, used_count, updated_at)
VALUES ($1, $2, $3, $4, NOW())
ON CONFLICT (player_id, addon_id) DO UPDATE SET owned_count = EXCLUDED.owned_count, used_count = EXCLUDED.used_count, updated_at = NOW()
`, addon.PlayerID, addon.AddonID, addon.OwnedCount, addon.UsedCount)
	return err
}

func (s *Store) ListAddonBalances(ctx context.Context, playerID string) ([]domain.AddonBalance, error) {
	rows, err := s.pool.Query(ctx, `SELECT player_id, addon_id, owned_count, used_count, updated_at FROM player_addons WHERE player_id = $1 ORDER BY addon_id`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var balances []domain.AddonBalance
	for rows.Next() {
		var addon domain.AddonBalance
		if err := rows.Scan(&addon.PlayerID, &addon.AddonID, &addon.OwnedCount, &addon.UsedCount, &addon.UpdatedAt); err != nil {
			return nil, err
		}
		balances = append(balances, addon)
	}
	return balances, rows.Err()
}

func (s *Store) AssignAddonToPlot(ctx context.Context, plotID string, playerID string, addonID string, quantity int) error {
	var ownedCount int
	var usedCount int
	if err := s.pool.QueryRow(ctx, `SELECT owned_count, used_count FROM player_addons WHERE player_id = $1 AND addon_id = $2`, playerID, addonID).Scan(&ownedCount, &usedCount); err != nil {
		return err
	}
	return withTx(ctx, s.pool, func(tx pgx.Tx) error {
		var existingQuantity int
		if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT quantity FROM plot_addons WHERE plot_id = $1::uuid AND addon_id = $2), 0)`, plotID, addonID).Scan(&existingQuantity); err != nil {
			return err
		}
		delta := quantity - existingQuantity
		if delta > 0 && ownedCount-usedCount < delta {
			return fmt.Errorf("insufficient addon balance for %s", addonID)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO plot_addons (plot_id, addon_id, quantity) VALUES ($1::uuid, $2, $3) ON CONFLICT (plot_id, addon_id) DO UPDATE SET quantity = EXCLUDED.quantity`, plotID, addonID, quantity); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE player_addons SET used_count = used_count + $3, updated_at = NOW() WHERE player_id = $1 AND addon_id = $2`, playerID, addonID, delta)
		return err
	})
}

func (s *Store) ListPlotAddons(ctx context.Context, plotID string) ([]domain.PlotAddonAssignment, error) {
	rows, err := s.pool.Query(ctx, `SELECT plot_id::text, addon_id, quantity, created_at FROM plot_addons WHERE plot_id = $1::uuid ORDER BY addon_id`, plotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var assignments []domain.PlotAddonAssignment
	for rows.Next() {
		var assignment domain.PlotAddonAssignment
		if err := rows.Scan(&assignment.PlotID, &assignment.AddonID, &assignment.Quantity, &assignment.CreatedAt); err != nil {
			return nil, err
		}
		assignments = append(assignments, assignment)
	}
	return assignments, rows.Err()
}

func (s *Store) RegisterNode(ctx context.Context, node domain.Node) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO nodes (name, base_url, capacity_mb, used_memory_mb, active_plot_count, last_heartbeat, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, NOW(), NOW(), NOW())
ON CONFLICT (name) DO UPDATE SET base_url = EXCLUDED.base_url, capacity_mb = EXCLUDED.capacity_mb, used_memory_mb = EXCLUDED.used_memory_mb, active_plot_count = EXCLUDED.active_plot_count, last_heartbeat = NOW(), updated_at = NOW()
`, node.Name, node.BaseURL, node.CapacityMB, node.UsedMemoryMB, node.ActivePlotCount)
	return err
}

func (s *Store) HeartbeatNode(ctx context.Context, name string, usedMemoryMB int, activePlotCount int) error {
	_, err := s.pool.Exec(ctx, `UPDATE nodes SET used_memory_mb = $2, active_plot_count = $3, last_heartbeat = NOW(), updated_at = NOW() WHERE name = $1`, name, usedMemoryMB, activePlotCount)
	return err
}

func (s *Store) ListNodes(ctx context.Context) ([]domain.Node, error) {
	rows, err := s.pool.Query(ctx, `SELECT name, base_url, capacity_mb, used_memory_mb, active_plot_count, last_heartbeat, created_at, updated_at FROM nodes ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var nodes []domain.Node
	for rows.Next() {
		var node domain.Node
		if err := rows.Scan(&node.Name, &node.BaseURL, &node.CapacityMB, &node.UsedMemoryMB, &node.ActivePlotCount, &node.LastHeartbeat, &node.CreatedAt, &node.UpdatedAt); err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	return nodes, rows.Err()
}

func (s *Store) SelectNodeForPlot(ctx context.Context) (domain.Node, error) {
	rows, err := s.pool.Query(ctx, `
SELECT name, base_url, capacity_mb, used_memory_mb, active_plot_count, last_heartbeat, created_at, updated_at
FROM nodes
WHERE last_heartbeat > NOW() - INTERVAL '2 minutes'
ORDER BY active_plot_count ASC, used_memory_mb ASC, capacity_mb DESC
LIMIT 1
`)
	if err != nil {
		return domain.Node{}, err
	}
	defer rows.Close()
	var nodes []domain.Node
	for rows.Next() {
		var node domain.Node
		if err := rows.Scan(&node.Name, &node.BaseURL, &node.CapacityMB, &node.UsedMemoryMB, &node.ActivePlotCount, &node.LastHeartbeat, &node.CreatedAt, &node.UpdatedAt); err != nil {
			return domain.Node{}, err
		}
		nodes = append(nodes, node)
	}
	if len(nodes) == 0 {
		return domain.Node{}, pgx.ErrNoRows
	}
	return nodes[0], nil
}

func (s *Store) EnqueueJob(ctx context.Context, nodeName string, plotID string, jobType domain.JobType, payload any) (domain.Job, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return domain.Job{}, err
	}
	var job domain.Job
	row := s.pool.QueryRow(ctx, `
INSERT INTO jobs (node_name, plot_id, job_type, status, payload)
VALUES ($1, $2::uuid, $3, $4, $5::jsonb)
RETURNING id::text, node_name, plot_id::text, job_type, status, payload, lease_owner, COALESCE(leased_at, NOW()), created_at, updated_at
`, nodeName, plotID, jobType, domain.JobStatusPending, encoded)
	if err := row.Scan(&job.ID, &job.NodeName, &job.PlotID, &job.Type, &job.Status, &job.Payload, &job.LeaseOwner, &job.LeasedAt, &job.CreatedAt, &job.UpdatedAt); err != nil {
		return domain.Job{}, err
	}
	job.Payload = normalizeJSONPayload(job.Payload)
	return job, nil
}

func (s *Store) ClaimNextJob(ctx context.Context, nodeName string, leaseOwner string) (domain.Job, error) {
	return withTxValue(ctx, s.pool, func(tx pgx.Tx) (domain.Job, error) {
		row := tx.QueryRow(ctx, `
WITH next_job AS (
	SELECT id
	FROM jobs
	WHERE node_name = $1 AND status = $2
	ORDER BY created_at
	FOR UPDATE SKIP LOCKED
	LIMIT 1
)
UPDATE jobs
SET status = $3, lease_owner = $4, leased_at = NOW(), updated_at = NOW()
WHERE id = (SELECT id FROM next_job)
RETURNING id::text, node_name, plot_id::text, job_type, status, payload, lease_owner, COALESCE(leased_at, NOW()), created_at, updated_at
`, nodeName, domain.JobStatusPending, domain.JobStatusClaimed, leaseOwner)
		var job domain.Job
		if err := row.Scan(&job.ID, &job.NodeName, &job.PlotID, &job.Type, &job.Status, &job.Payload, &job.LeaseOwner, &job.LeasedAt, &job.CreatedAt, &job.UpdatedAt); err != nil {
			return domain.Job{}, err
		}
		job.Payload = normalizeJSONPayload(job.Payload)
		return job, nil
	})
}

func (s *Store) CompleteJob(ctx context.Context, jobID string, success bool, result any, errMessage string) error {
	status := domain.JobStatusCompleted
	if !success {
		status = domain.JobStatusFailed
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE jobs SET status = $2, result = $3::jsonb, error_message = $4, updated_at = NOW() WHERE id = $1::uuid`, jobID, status, encoded, errMessage)
	return err
}

func (s *Store) BeginPlotStart(ctx context.Context, plotID string, nodeName string, serverName string, startupPhase string, startupMessage string) error {
	commandTag, err := s.pool.Exec(ctx, `
UPDATE plots
SET runtime_state = $2, assigned_node = $3, server_name = $4, startup_phase = $5, startup_message = $6, updated_at = NOW()
WHERE id = $1::uuid AND runtime_state NOT IN ($7, $8, $9)
`, plotID, domain.PlotStateStarting, nodeName, serverName, startupPhase, startupMessage, domain.PlotStateStarting, domain.PlotStateSaving, domain.PlotStateDeleting)
	if err != nil {
		return err
	}
	if commandTag.RowsAffected() == 0 {
		return fmt.Errorf("plot %s is busy", plotID)
	}
	return nil
}

func (s *Store) UpdatePlotStartupProgress(ctx context.Context, plotID string, startupPhase string, startupMessage string) error {
	_, err := s.pool.Exec(ctx, `
UPDATE plots
SET startup_phase = $2, startup_message = $3, updated_at = NOW()
WHERE id = $1::uuid
`, plotID, startupPhase, startupMessage)
	return err
}

func (s *Store) MarkPlotReady(ctx context.Context, plotID string, nodeName string, serverName string, host string, port int) error {
	_, err := s.pool.Exec(ctx, `
UPDATE plots
SET runtime_state = $2, assigned_node = $3, server_name = $4, server_host = $5, server_port = $6, startup_phase = $7, startup_message = $8, updated_at = NOW()
WHERE id = $1::uuid
`, plotID, domain.PlotStateReady, nodeName, serverName, host, port, domain.PlotStartupPhaseReady, "Plot server is ready")
	return err
}

func (s *Store) UpdatePlotActivity(ctx context.Context, plotID string, playerCount int) error {
	state := domain.PlotStateActive
	if playerCount == 0 {
		state = domain.PlotStateIdle
	}
	_, err := s.pool.Exec(ctx, `
UPDATE plots
SET active_player_count = $2,
    runtime_state = $3,
    last_player_at = CASE WHEN $2 > 0 THEN NOW() ELSE last_player_at END,
    last_empty_at = CASE WHEN $2 = 0 THEN NOW() ELSE last_empty_at END,
    updated_at = NOW()
WHERE id = $1::uuid
`, plotID, playerCount, state)
	return err
}

func (s *Store) QueueIdleSaves(ctx context.Context, idleTimeout time.Duration) ([]domain.Plot, error) {
	rows, err := s.pool.Query(ctx, `
UPDATE plots
SET runtime_state = $2, updated_at = NOW()
WHERE runtime_state = $3 AND active_player_count = 0 AND last_empty_at <= NOW() - ($1 * INTERVAL '1 second')
RETURNING id::text, owner_id, name, template_name, mode, runtime_state, startup_phase, startup_message, whitelist_enabled, assigned_node, server_name, server_host, server_port, snapshot_path, snapshot_bytes, active_player_count, last_player_at, last_empty_at, created_at, updated_at
`, int(idleTimeout.Seconds()), domain.PlotStateSaving, domain.PlotStateIdle)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return readPlots(rows)
}

func (s *Store) MarkPlotStored(ctx context.Context, plotID string, snapshotPath string, snapshotBytes int64) error {
	_, err := s.pool.Exec(ctx, `
UPDATE plots
SET runtime_state = $2, snapshot_path = $3, snapshot_bytes = $4, active_player_count = 0, server_host = '', server_port = 0, startup_phase = '', startup_message = '', updated_at = NOW()
WHERE id = $1::uuid
`, plotID, domain.PlotStateStored, snapshotPath, snapshotBytes)
	return err
}

func (s *Store) MarkPlotStopped(ctx context.Context, plotID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE plots SET runtime_state = $2, active_player_count = 0, server_host = '', server_port = 0, startup_phase = '', startup_message = '', updated_at = NOW() WHERE id = $1::uuid`, plotID, domain.PlotStateCold)
	return err
}

func (s *Store) GetPlotAccess(ctx context.Context, plotID string, playerID string) (bool, bool, error) {
	plot, err := s.GetPlot(ctx, plotID)
	if err != nil {
		return false, false, err
	}
	if plot.OwnerID == playerID {
		return true, true, nil
	}
	if !plot.WhitelistEnabled {
		return plot.Mode == domain.PlotModePlay, false, nil
	}
	row := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM plot_members WHERE plot_id = $1::uuid AND player_id = $2 AND role IN ($3, $4, $5))`, plotID, playerID, domain.PlotRoleVisitor, domain.PlotRoleBuild, domain.PlotRoleDev)
	var allowed bool
	if err := row.Scan(&allowed); err != nil {
		return false, false, err
	}
	devRow := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM plot_members WHERE plot_id = $1::uuid AND player_id = $2 AND role = $3)`, plotID, playerID, domain.PlotRoleDev)
	var canDev bool
	if err := devRow.Scan(&canDev); err != nil {
		return false, false, err
	}
	if plot.Mode != domain.PlotModePlay && !canDev {
		return false, canDev, nil
	}
	return allowed, canDev, nil
}

func scanPlot(row pgx.Row, plot *domain.Plot) error {
	return row.Scan(&plot.ID, &plot.OwnerID, &plot.Name, &plot.TemplateName, &plot.Mode, &plot.RuntimeState, &plot.StartupPhase, &plot.StartupMessage, &plot.WhitelistEnabled, &plot.AssignedNode, &plot.ServerName, &plot.ServerHost, &plot.ServerPort, &plot.SnapshotPath, &plot.SnapshotBytes, &plot.ActivePlayerCount, &plot.LastPlayerAt, &plot.LastEmptyAt, &plot.CreatedAt, &plot.UpdatedAt)
}

func readPlots(rows pgx.Rows) ([]domain.Plot, error) {
	var plots []domain.Plot
	for rows.Next() {
		var plot domain.Plot
		if err := scanPlot(rows, &plot); err != nil {
			return nil, err
		}
		plots = append(plots, plot)
	}
	return plots, rows.Err()
}

func normalizeJSONPayload(payload []byte) []byte {
	if len(payload) == 0 {
		return payload
	}

	var decoded string
	if err := json.Unmarshal(payload, &decoded); err == nil {
		trimmed := strings.TrimSpace(decoded)
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			return []byte(decoded)
		}
	}

	return payload
}

func withTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func withTxValue[T any](ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) (T, error)) (T, error) {
	var zero T
	tx, err := pool.Begin(ctx)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback(ctx)
	value, err := fn(tx)
	if err != nil {
		return zero, err
	}
	if err := tx.Commit(ctx); err != nil {
		return zero, err
	}
	return value, nil
}
