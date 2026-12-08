package dashboard

import (
	"bizMate/async"
	"time"
)

type FormResponse struct {
	Active   int64 `json:"active"`
	Inactive int64 `json:"inactive"`
}

// ActivationResponse is the onboarding funnel of one workspace. Activation is
// defined as receiving the first form response: a workspace that gets one has
// completed the register → workspace → invite → response journey.
type ActivationResponse struct {
	Members         int64      `json:"members"`
	PendingInvites  int64      `json:"pendingInvites"`
	Forms           int64      `json:"forms"`
	Responses       int64      `json:"responses"`
	Activated       bool       `json:"activated"`
	FirstResponseAt *time.Time `json:"firstResponseAt"`
}

type DashboardResponse struct {
	Form       FormResponse       `json:"form"`
	Users      int64              `json:"users"`
	Activation ActivationResponse `json:"activation"`
}

var localDashboardCache *async.LocalCache[string, DashboardResponse] = async.NewLocalCache[string, DashboardResponse](
	"workspaceDashboard",
	100,
	30*time.Minute,
	nil,
)

func addDashboardToLocalCache(workspaceID string, response DashboardResponse) {
	localDashboardCache.Set(workspaceID, response)
}

func getDashboardFromLocalCache(workspaceID string) (DashboardResponse, bool) {
	return localDashboardCache.Get(workspaceID)
}
