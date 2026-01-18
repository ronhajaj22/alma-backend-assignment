package api

import (
	"context"
	"testing"

	"github.com/alma/assignment/db"
	"github.com/alma/assignment/models"
)

func TestGetCatalog(t *testing.T) {
	ctx := context.Background()
	database := db.New()
	setupTestSchema(ctx, database)
	apiBackend := New(database)

	// Test 1: Verify GetCatalog returns empty result for empty database
	catalog, err := apiBackend.GetCatalog(ctx)
    if err != nil {
        t.Fatalf("GetCatalog failed on empty DB: %v", err)
    }
    if len(catalog) != 0 {
        t.Errorf("Expected empty catalog for empty DB, got %d items", len(catalog))
    }

	// Test 2: Insert test data - one service with one endpoint component containing PII
	database.Insert(ctx, TableAppItems, db.Record{
		"id":         "test-service",
		"name":       "test-service",
		"type":       "SERVICE",
		"span_count": 5,
	})

	database.Insert(ctx, TableComponents, db.Record{
		"id":             "test-service_/test",
		"app_item_id":    "test-service",
		"component_type": CompTypeEndpoint,
		"value":          "/test",
		"piis":           []models.PIIType{models.PIITypeEmail},
	})

	// Test 3: Verify GetCatalog returns the inserted service with correct data
	catalog, err = apiBackend.GetCatalog(ctx)
	if err != nil {
		t.Fatalf("GetCatalog failed after inserting data: %v", err)
	}

	if len(catalog) == 0 {
		t.Error("Expected catalog to have items after insertion, got 0")
	}

	// Test 4: Verify the service details are correct
	found := false
	for _, item := range catalog {
		if item.Name == "test-service" {
			found = true

			// Check service type is correctly retrieved
			if item.Type != "SERVICE" {
				t.Errorf("Expected service type 'SERVICE', got %s", item.Type)
			}

			// Check components array is populated
			if len(item.Components) == 0 {
				t.Error("Expected components array to be populated, got empty array")
			}

			// Check component details
			if len(item.Components) > 0 {
				comp := item.Components[0]
				if comp.ComponentType != CompTypeEndpoint {
					t.Errorf("Expected component type %s, got %s", CompTypeEndpoint, comp.ComponentType)
				}
				if comp.Path != "/test" {
					t.Errorf("Expected component path '/test', got %s", comp.Path)
				}
				// Verify PIIs are included in catalog (unlike connections)
				if len(comp.PIIs) == 0 {
					t.Error("Expected PIIs to be included in catalog components")
				}
			}
		}
	}

	if !found {
		t.Error("Expected to find test-service in catalog after insertion")
	}
}

func TestGetConnections(t *testing.T) {
	ctx := context.Background()
	database := db.New()
	setupTestSchema(ctx, database)
	apiBackend := New(database)

	// Test 1: Verify empty database returns empty connections
	connections, err := apiBackend.GetConnections(ctx)
	if err != nil {
		t.Fatalf("GetConnections failed on empty DB: %v", err)
	}
	if len(connections) != 0 {
		t.Errorf("Expected empty connections for empty DB, got %d connections", len(connections))
	}

	// Test 2: Insert test data - one connection from internet to service
	database.Insert(ctx, TableConnections, db.Record{
		"id":          "internet_to_service",
		"source":      "internet",
		"destination": "test-service",
	})

	// Insert component for the destination service with PII
	database.Insert(ctx, TableComponents, db.Record{
		"id":             "test-service_/test",
		"app_item_id":    "test-service",
		"component_type": CompTypeEndpoint,
		"value":          "/test",
		"piis":           []models.PIIType{models.PIITypeEmail},
	})

	// Test 3: Verify connections are retrieved correctly
	connections, err = apiBackend.GetConnections(ctx)
	if err != nil {
		t.Fatalf("GetConnections failed after inserting data: %v", err)
	}

	if len(connections) == 0 {
		t.Error("Expected connections to be returned after insertion")
	}

	// Test 4: Verify connection details
	found := false
	for _, conn := range connections {
		if conn.Source == "internet" && conn.Destination == "test-service" {
			found = true

			// Check that components are attached to destination
			if len(conn.Components) == 0 {
				t.Error("Expected components to be attached to connection destination")
			}

			// Check component details (PIIs should NOT be included in connections)
			if len(conn.Components) > 0 {
				comp := conn.Components[0]
				if comp.ComponentType != CompTypeEndpoint {
					t.Errorf("Expected component type %s, got %s", CompTypeEndpoint, comp.ComponentType)
				}
				if comp.Path != "/test" {
					t.Errorf("Expected component path '/test', got %s", comp.Path)
				}
				// Verify PIIs are NOT included in connection components
				// (ConnectionComponent struct doesn't have PIIs field)
				if comp.ComponentType == CompTypeEndpoint && comp.Path == "" {
					t.Error("Expected component path to be preserved")
				}
			}
		}
	}

	if !found {
		t.Error("Expected to find internet->test-service connection")
	}
}

func TestGetBusinessImpact(t *testing.T) {
	ctx := context.Background()
	database := db.New()
	setupTestSchema(ctx, database)
	apiBackend := New(database)

	// Test 1: Verify empty database returns empty results
	impact, err := apiBackend.GetBusinessImpact(ctx)
	if err != nil {
		t.Fatalf("GetBusinessImpact failed on empty DB: %v", err)
	}
	if len(impact) != 0 {
		t.Errorf("Expected empty results for empty DB, got %d items", len(impact))
	}

	// Test 2: Insert test data with two services and internet connection
	// test-service: 10 spans, 2 PII types, exposed to internet
	database.Insert(ctx, TableAppItems, db.Record{
		"id":         "test-service",
		"name":       "test-service",
		"type":       "SERVICE",
		"span_count": 10,
	})

	// other-service: 5 spans, no PIIs, not exposed to internet
	database.Insert(ctx, TableAppItems, db.Record{
		"id":         "other-service",
		"name":       "other-service",
		"type":       "SERVICE",
		"span_count": 5,
	})

	// Internet connection to test-service (makes it exposed)
	database.Insert(ctx, TableConnections, db.Record{
		"id":          "internet_to_test-service",
		"source":      "internet",
		"destination": "test-service",
	})

	// Component with 2 PII types for test-service
	database.Insert(ctx, TableComponents, db.Record{
		"id":             "test-service_/test",
		"app_item_id":    "test-service",
		"component_type": CompTypeEndpoint,
		"value":          "/test",
		"piis":           []models.PIIType{models.PIITypeEmail, models.PIITypePhone},
	})

	// Test 3: Verify business impact calculations
	impact, err = apiBackend.GetBusinessImpact(ctx)
	if err != nil {
		t.Fatalf("GetBusinessImpact failed after inserting data: %v", err)
	}

	if len(impact) == 0 {
		t.Error("Expected business impact results after inserting data")
	}

	// Test 4: Verify test-service calculations
	found := false
	for _, item := range impact {
		if item.Name == "test-service" {
			found = true

			// Check total score is within valid range
			if item.Score < 0 || item.Score > 100 {
				t.Errorf("Expected score between 0-100, got %f", item.Score)
			}

			// Check PII score: 2 PII types * 15 = 30
			if item.Breakdown.PIIScore != 30.0 {
				t.Errorf("Expected PII score 30.0 (2 PII types), got %f", item.Breakdown.PIIScore)
			}

			// Check traffic score: (10 / 15) * 100 = ~66.67
			totalSpans := 10 + 5 // test-service + other-service
			expectedTraffic := (10.0 / float64(totalSpans)) * 100
			if item.Breakdown.TrafficScore != expectedTraffic {
				t.Errorf("Expected traffic score %f, got %f", expectedTraffic, item.Breakdown.TrafficScore)
			}

			// Check exposure score: 100 (connected to internet)
			if item.Breakdown.ExposureScore != 100.0 {
				t.Errorf("Expected exposure score 100 (exposed to internet), got %f", item.Breakdown.ExposureScore)
			}

			// Check risk level is set
			if item.RiskLevel == "" {
				t.Error("Expected risk level to be set based on score")
			}

			// Verify final score calculation: (30*0.4) + (traffic*0.3) + (100*0.3)
			expectedScore := (30.0 * 0.4) + (expectedTraffic * 0.3) + (100.0 * 0.3)
			if item.Score != expectedScore {
				t.Errorf("Expected final score %f, got %f", expectedScore, item.Score)
			}
		}
	}

	if !found {
		t.Error("Expected to find test-service in business impact results")
	}
}

func TestConvertToConnectionComponents(t *testing.T) {
	// Test 1: Convert components with different types and PIIs
	components := []models.Component{
		{
			ComponentType: CompTypeEndpoint,
			Path:          "/api/test",
			Query:         "", // Should be ignored for endpoints
			Topic:         "", // Should be ignored for endpoints
			PIIs:          []models.PIIType{models.PIITypeEmail},
		},
		{
			ComponentType: CompTypeQuery,
			Path:          "", // Should be ignored for queries
			Query:         "SELECT * FROM users",
			Topic:         "", // Should be ignored for queries
			PIIs:          []models.PIIType{models.PIITypePhone},
		},
		{
			ComponentType: CompTypeQueue,
			Path:          "", // Should be ignored for queues
			Query:         "", // Should be ignored for queues
			Topic:         "orders-topic",
			PIIs:          []models.PIIType{models.PIITypeCreditCard},
		},
	}

	// Test 2: Verify conversion preserves correct fields and excludes PIIs
	connectionComponents := convertToConnectionComponents(components)
	if len(connectionComponents) != 3 {
		t.Errorf("Expected 3 connection components, got %d", len(connectionComponents))
		return
	}

	// Check endpoint component
	endpointComp := connectionComponents[0]
	if endpointComp.ComponentType != CompTypeEndpoint {
		t.Errorf("Expected component type %s, got %s", CompTypeEndpoint, endpointComp.ComponentType)
	}
	if endpointComp.Path != "/api/test" {
		t.Errorf("Expected Path '/api/test', got %s", endpointComp.Path)
	}
	if endpointComp.Query != "" {
		t.Errorf("Expected Query to be empty for endpoint, got %s", endpointComp.Query)
	}
	if endpointComp.Topic != "" {
		t.Errorf("Expected Topic to be empty for endpoint, got %s", endpointComp.Topic)
	}

	// Check query component
	queryComp := connectionComponents[1]
	if queryComp.ComponentType != CompTypeQuery {
		t.Errorf("Expected component type %s, got %s", CompTypeQuery, queryComp.ComponentType)
	}
	if queryComp.Query != "SELECT * FROM users" {
		t.Errorf("Expected Query 'SELECT * FROM users', got %s", queryComp.Query)
	}
	if queryComp.Path != "" {
		t.Errorf("Expected Path to be empty for query, got %s", queryComp.Path)
	}
	if queryComp.Topic != "" {
		t.Errorf("Expected Topic to be empty for query, got %s", queryComp.Topic)
	}

	// Check queue component
	queueComp := connectionComponents[2]
	if queueComp.ComponentType != CompTypeQueue {
		t.Errorf("Expected component type %s, got %s", CompTypeQueue, queueComp.ComponentType)
	}
	if queueComp.Topic != "orders-topic" {
		t.Errorf("Expected Topic 'orders-topic', got %s", queueComp.Topic)
	}
	if queueComp.Path != "" {
		t.Errorf("Expected Path to be empty for queue, got %s", queueComp.Path)
	}
	if queueComp.Query != "" {
		t.Errorf("Expected Query to be empty for queue, got %s", queueComp.Query)
	}

	// Test 3: Empty slice handling
	emptyComponents := convertToConnectionComponents([]models.Component{})
	if len(emptyComponents) != 0 {
		t.Errorf("Expected empty slice for empty input, got %d elements", len(emptyComponents))
	}

	// Test 4: Nil slice handling
	nilComponents := convertToConnectionComponents(nil)
	if nilComponents == nil {
		t.Error("Expected empty slice for nil input, got nil")
	}
	if len(nilComponents) != 0 {
		t.Errorf("Expected empty slice for nil input, got %d elements", len(nilComponents))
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
