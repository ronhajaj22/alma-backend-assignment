package processor

import (
	"context"
	"testing"
	"time"

	"github.com/alma/assignment/db"
	"github.com/alma/assignment/models"
)

func TestProcess(t *testing.T) {
	ctx := context.Background()
	database := db.New()
	processor := New(database)

	// Setup database schema
	setupTestSchema(ctx, database)

	// Create test spans
	spans := []models.RawSpan{
		{
			Id:    "span-1",
			Kind:  "SERVER",
			Name:  "test-span",
			StartAt: time.Now(),
			EndAt:   time.Now().Add(time.Second),
			Attributes: map[string]string{
				AttrSource:      "internet",
				AttrDestination: "test-service",
				AttrSpanType:    SpanTypeNetwork,
				AttrHTTPPath:    "/test",
				AttrHTTPBody:    `{"email": "test@example.com"}`,
			},
		},
		{
			Id:    "span-2",
			Kind:  "CLIENT",
			Name:  "test-span-2",
			StartAt: time.Now(),
			EndAt:   time.Now().Add(time.Second),
			Attributes: map[string]string{
				AttrSource:      "test-service",
				AttrDestination: "test-db",
				AttrSpanType:    SpanTypeQuery,
				AttrDBQuery:     "SELECT * FROM users",
			},
		},
	}

	// Process spans
	err := processor.Process(ctx, spans)
	if err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	// Verify app items were created
	appItems, err := database.Select(ctx, TableAppItems).Execute(ctx)
	if err != nil {
		t.Fatalf("Failed to query app_items: %v", err)
	}

	if len(appItems) == 0 {
		t.Error("Expected app items to be created, got 0")
	}

	// Verify connections were created
	connections, err := database.Select(ctx, TableConnections).Execute(ctx)
	if err != nil {
		t.Fatalf("Failed to query connections: %v", err)
	}

	if len(connections) == 0 {
		t.Error("Expected connections to be created, got 0")
	}

	// Verify components were created
	components, err := database.Select(ctx, TableComponents).Execute(ctx)
	if err != nil {
		t.Fatalf("Failed to query components table: %v", err)
	}

	if len(components) == 0 {
		t.Error("Expected components to be created, got 0")
	}
}

func TestDetectPII(t *testing.T) {
	processor := New(db.New())

	tests := []struct {
		name     string
		span     models.RawSpan
		expected []models.PIIType
	}{
		{
			name: "detect email",
			span: models.RawSpan{
				Attributes: map[string]string{
					AttrHTTPBody: `{"email": "test@example.com"}`,
				},
			},
			expected: []models.PIIType{models.PIITypeEmail},
		},
		{
			name: "detect phone",
			span: models.RawSpan{
				Attributes: map[string]string{
					AttrHTTPRespBody: `{"phone": "+1-555-123-4567"}`,
				},
			},
			expected: []models.PIIType{models.PIITypePhone},
		},
		{
			name: "detect credit card",
			span: models.RawSpan{
				Attributes: map[string]string{
					AttrHTTPBody: `{"credit_card": {"number": "4532015112830366"}}`,
				},
			},
			expected: []models.PIIType{models.PIITypeCreditCard},
		},
		{
			name: "detect multiple PIIs",
			span: models.RawSpan{
				Attributes: map[string]string{
					AttrHTTPBody:     `{"email": "test@example.com"}`,
					AttrHTTPRespBody: `{"phone": "+1-555-123-4567"}`,
				},
			},
			expected: []models.PIIType{models.PIITypeEmail, models.PIITypePhone},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := processor.detectPII(tt.span)
			if len(result) != len(tt.expected) {
				t.Errorf("Expected %d PIIs, got %d", len(tt.expected), len(result))
			}

			// Check if all expected PIIs are present
			resultMap := make(map[models.PIIType]bool)
			for _, pii := range result {
				resultMap[pii] = true
			}

			for _, expected := range tt.expected {
				if !resultMap[expected] {
					t.Errorf("Expected PII %s not found in result", expected)
				}
			}
		})
	}
}

func TestResolveAppType(t *testing.T) {
	processor := New(db.New())

	tests := []struct {
		name     string
		appName  string
		spanType string
		isSource bool
		expected string
	}{
		{"internet source", "internet", SpanTypeNetwork, true, ItemTypeInternet},
		{"service source", "my-service", SpanTypeNetwork, true, ItemTypeService},
		{"database destination", "postgres-db", SpanTypeQuery, false, ItemTypeDatabase},
		{"queue destination", "kafka", SpanTypeMessage, false, ItemTypeQueue},
		{"service destination", "my-service", SpanTypeNetwork, false, ItemTypeService},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := processor.resolveAppType(tt.appName, tt.spanType, tt.isSource)
			if result != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestResolveComponentType(t *testing.T) {
	processor := New(db.New())

	tests := []struct {
		name     string
		spanType string
		expected string
	}{
		{"network to endpoint", SpanTypeNetwork, CompTypeEndpoint},
		{"query to query", SpanTypeQuery, CompTypeQuery},
		{"message to queue", SpanTypeMessage, CompTypeQueue},
		{"unknown type", "UNKNOWN", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := processor.resolveComponentType(tt.spanType)
			if result != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func setupTestSchema(ctx context.Context, database *db.DB) {
	database.CreateTable(ctx, db.TableSchema{
		Name:       TableAppItems,
		PrimaryKey: "id",
		Fields: []db.Field{
			{Name: "id", Type: db.FieldTypeString},
			{Name: "name", Type: db.FieldTypeString},
			{Name: "type", Type: db.FieldTypeString},
			{Name: "span_count", Type: db.FieldTypeInt},
		},
	})

	database.CreateTable(ctx, db.TableSchema{
		Name:       TableConnections,
		PrimaryKey: "id",
		Fields: []db.Field{
			{Name: "id", Type: db.FieldTypeString},
			{Name: "source", Type: db.FieldTypeString},
			{Name: "destination", Type: db.FieldTypeString},
		},
	})

	database.CreateTable(ctx, db.TableSchema{
		Name:       TableComponents,
		PrimaryKey: "id",
		Fields: []db.Field{
			{Name: "id", Type: db.FieldTypeString},
			{Name: "app_item_id", Type: db.FieldTypeString},
			{Name: "component_type", Type: db.FieldTypeString},
			{Name: "value", Type: db.FieldTypeString},
			{Name: "piis", Type: db.FieldTypeString},
		},
	})
}
