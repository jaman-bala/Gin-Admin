// Package domain provides the analytics module's models for reporting and statistics.
package domain

// UserStats represents aggregated user statistics for dashboard reporting.
// The JSON tags are the API contract (and the cached form, see the usecase).
type UserStats struct {
	Total        int64 `json:"total"`
	Active       int64 `json:"active"`
	Inactive     int64 `json:"inactive"`
	Admins       int64 `json:"admins"`
	NewThisMonth int64 `json:"new_this_month"`
} // @name UserStats
