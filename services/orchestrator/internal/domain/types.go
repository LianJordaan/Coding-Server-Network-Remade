package domain

import (
	"encoding/json"
	"time"
)

type PlotMode string

type PlotState string

type PlotRole string

type JobType string

type JobStatus string

const (
	PlotModePlay  PlotMode = "play"
	PlotModeDev   PlotMode = "dev"
	PlotModeBuild PlotMode = "build"
)

const (
	PlotStateCold       PlotState = "cold"
	PlotStateStarting   PlotState = "starting"
	PlotStateReady      PlotState = "ready"
	PlotStateActive     PlotState = "active"
	PlotStateIdle       PlotState = "idle_pending"
	PlotStateSaving     PlotState = "saving"
	PlotStateStored     PlotState = "stored"
	PlotStateStopping   PlotState = "stopping"
	PlotStateFailed     PlotState = "failed"
	PlotStateDeleting   PlotState = "deleting"
)

const (
	PlotStartupPhaseNone      = ""
	PlotStartupPhaseQueued    = "queued"
	PlotStartupPhaseCreating  = "creating"
	PlotStartupPhaseRestoring = "restoring"
	PlotStartupPhaseBooting   = "booting"
	PlotStartupPhaseReady     = "ready"
	PlotStartupPhaseFailed    = "failed"
)

const (
	PlotRoleVisitor PlotRole = "visitor"
	PlotRoleBuild   PlotRole = "build"
	PlotRoleDev     PlotRole = "dev"
	PlotRoleOwner   PlotRole = "owner"
)

const (
	JobTypeStart JobType = "start_plot"
	JobTypeSave  JobType = "save_plot"
	JobTypeStop  JobType = "stop_plot"
)

const (
	JobStatusPending   JobStatus = "pending"
	JobStatusClaimed   JobStatus = "claimed"
	JobStatusCompleted JobStatus = "completed"
	JobStatusFailed    JobStatus = "failed"
)

type Plot struct {
	ID               string    `json:"id"`
	OwnerID          string    `json:"ownerId"`
	Name             string    `json:"name"`
	TemplateName     string    `json:"templateName"`
	Mode             PlotMode  `json:"mode"`
	RuntimeState     PlotState `json:"runtimeState"`
	StartupPhase     string    `json:"startupPhase,omitempty"`
	StartupMessage   string    `json:"startupMessage,omitempty"`
	WhitelistEnabled bool      `json:"whitelistEnabled"`
	AssignedNode     string    `json:"assignedNode,omitempty"`
	ServerName       string    `json:"serverName,omitempty"`
	ServerHost       string    `json:"serverHost,omitempty"`
	ServerPort       int       `json:"serverPort,omitempty"`
	SnapshotPath     string    `json:"snapshotPath,omitempty"`
	SnapshotBytes    int64     `json:"snapshotBytes,omitempty"`
	ActivePlayerCount int      `json:"activePlayerCount"`
	LastPlayerAt     time.Time `json:"lastPlayerAt"`
	LastEmptyAt      time.Time `json:"lastEmptyAt"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type PlotMember struct {
	PlotID    string   `json:"plotId"`
	PlayerID  string   `json:"playerId"`
	Role      PlotRole `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

type Node struct {
	Name            string    `json:"name"`
	BaseURL         string    `json:"baseUrl"`
	CapacityMB      int       `json:"capacityMb"`
	UsedMemoryMB    int       `json:"usedMemoryMb"`
	ActivePlotCount int       `json:"activePlotCount"`
	LastHeartbeat   time.Time `json:"lastHeartbeat"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type RankEntitlement struct {
	PlayerID            string    `json:"playerId"`
	RankID              string    `json:"rankId"`
	MaxPlots            int       `json:"maxPlots"`
	MaxConcurrentPlots  int       `json:"maxConcurrentPlots"`
	MaxDimensions       int       `json:"maxDimensions"`
	PlotSizeTier        string    `json:"plotSizeTier"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

type AddonBalance struct {
	PlayerID   string    `json:"playerId"`
	AddonID    string    `json:"addonId"`
	OwnedCount int       `json:"ownedCount"`
	UsedCount  int       `json:"usedCount"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type PlotAddonAssignment struct {
	PlotID     string    `json:"plotId"`
	AddonID    string    `json:"addonId"`
	Quantity   int       `json:"quantity"`
	CreatedAt  time.Time `json:"createdAt"`
}

type Job struct {
	ID           string    `json:"id"`
	NodeName     string    `json:"nodeName"`
	PlotID       string    `json:"plotId"`
	Type         JobType   `json:"type"`
	Status       JobStatus `json:"status"`
	Payload      json.RawMessage `json:"payload"`
	LeaseOwner   string    `json:"leaseOwner,omitempty"`
	LeasedAt     time.Time `json:"leasedAt"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}
