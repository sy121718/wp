package orderdto

import "time"

type TrackingEvent struct {
	TrackingNo  string
	CarrierName string
	OccurredAt  time.Time
	Status      string
	Location    string
	Detail      string
}

type TrackingRow struct {
	TrackingEvent
	Line      int
	OrderNo   string
	Issue     string
	Duplicate bool
}

type TrackingBatch struct {
	ProjectID string
	CSV       string
	Revision  string
	Rows      []TrackingRow
	Invalid   int
	Existing  int
	New       int
	Applied   bool
	CanApply  bool
}
