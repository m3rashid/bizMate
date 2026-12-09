package dashboard

import (
	"math"
	"time"

	"bizMate/repository"
)

const shareViewedWindow = 24 * time.Hour

func buildLoopHealth(
	forms []repository.ListWorkspaceFormTimesRow,
	views []repository.FirstFormEvent,
	responses []repository.FirstFormEvent,
	triage repository.FormResponseTriageStats,
) LoopHealthResponse {
	loop := LoopHealthResponse{
		FormsShared:      len(forms),
		Responses:        triage.Total,
		ResponsesActedOn: triage.Triaged,
	}

	firstView := make(map[string]time.Time, len(views))
	for _, view := range views {
		firstView[view.FormID] = view.FirstAt
	}
	firstResponse := make(map[string]time.Time, len(responses))
	for _, response := range responses {
		firstResponse[response.FormID] = response.FirstAt
	}

	var totalResponseSeconds int64
	var respondedForms int
	for _, form := range forms {
		createdAt := form.CreatedAt.Time
		if viewedAt, ok := firstView[form.ID.String()]; ok && !viewedAt.After(createdAt.Add(shareViewedWindow)) {
			loop.FormsViewedWithin24h++
		}
		if respondedAt, ok := firstResponse[form.ID.String()]; ok {
			seconds := int64(respondedAt.Sub(createdAt).Seconds())
			if seconds < 0 {
				seconds = 0
			}
			totalResponseSeconds += seconds
			respondedForms++
		}
	}

	if loop.FormsShared > 0 {
		loop.ViewRate = percent(int64(loop.FormsViewedWithin24h), int64(loop.FormsShared))
	}
	if respondedForms > 0 {
		average := totalResponseSeconds / int64(respondedForms)
		loop.AvgTimeToFirstResponseSeconds = &average
	}
	if triage.Total > 0 {
		loop.ActedOnRate = percent(triage.Triaged, triage.Total)
	}

	return loop
}

// percent returns 0-100 rounded to one decimal.
func percent(part, total int64) float64 {
	return math.Round(1000*float64(part)/float64(total)) / 10
}
