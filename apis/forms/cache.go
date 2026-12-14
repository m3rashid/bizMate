package forms

import (
	"time"

	"bizMate/utils"

	"github.com/google/uuid"
)

var localFormAnalyticsCache *utils.LocalCache[string, FormAnalysisResponse] = utils.NewLocalCache[string, FormAnalysisResponse]("formAnalytics", 100, 1*time.Hour, nil)

func addFormAnalyticsToCache(formId uuid.UUID, formAnalytics FormAnalysisResponse) {
	localFormAnalyticsCache.Set(formId.String(), formAnalytics)
}

func getFormAnalyticsFromCache(formId uuid.UUID) (FormAnalysisResponse, bool) {
	return localFormAnalyticsCache.Get(formId.String())
}

func invalidateFormAnalyticsCache(formId uuid.UUID) {
	localFormAnalyticsCache.Delete(formId.String())
}
