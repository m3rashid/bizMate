package repository

// LogData is the free-form payload of an activity log; the Mongo store imports it.
type LogData map[string]interface{}
