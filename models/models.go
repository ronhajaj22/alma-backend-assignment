package models

import "time"

type RawSpan struct {
	Id         string            `json:"id"`
	Kind       string            `json:"kind"`
	Name       string            `json:"name"`
	StartAt    time.Time         `json:"start_at"`
	EndAt      time.Time         `json:"end_at"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type RawSpansFile struct {
	Spans []RawSpan `json:"spans"`
}

type PIIType string

const (
	PIITypePassword   PIIType = "PASSWORD"
    PIITypeEmail       PIIType = "EMAIL"
    PIITypePhone       PIIType = "PHONE"
    PIITypeCreditCard  PIIType = "CREDIT_CARD"
)

var PIITypes = []PIIType{
	PIITypePassword,
	PIITypeEmail,
	PIITypePhone,
	PIITypeCreditCard,
}

type AppItem struct {
    Name       string      `json:"name"`
    Type       string      `json:"type"`
    Components []Component `json:"components"`
}

type Component struct {
    ComponentType string     `json:"component_type"`
    Path          string     `json:"path,omitempty"`
    Query         string     `json:"query,omitempty"`
    Topic         string     `json:"topic,omitempty"`
    PIIs          []PIIType  `json:"piis"`
}

type ConnectionComponent struct {
    ComponentType string     `json:"component_type"`
    Path          string     `json:"path,omitempty"`
    Query         string     `json:"query,omitempty"`
    Topic         string     `json:"topic,omitempty"`
}
	
type Connection struct {
    Source      string      `json:"source"`
    Destination string      `json:"destination"`
    Components  []ConnectionComponent `json:"components"`
}

type ImpactBreakdown struct {
	PIIScore      float64 `json:"pii_score"`
	TrafficScore  float64 `json:"traffic_score"`
	ExposureScore float64 `json:"exposure_score"`
}

type BusinessImpact struct {
	Name      string          `json:"name"`
	Score     float64         `json:"score"`
	Breakdown ImpactBreakdown `json:"breakdown"`
	RiskLevel string          `json:"risk_level"`
}