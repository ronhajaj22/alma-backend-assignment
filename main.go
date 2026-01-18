package main

import (
	"context"
	"fmt"
	"os"
	"encoding/json"
	"github.com/alma/assignment/backend/processor"
	"github.com/alma/assignment/backend/api"
	"github.com/alma/assignment/db"
	"github.com/alma/assignment/ebpf_agent"
)

func main() {
	ctx := context.Background()

	// Initialize database
	dbInstance := db.New()
	if dbInstance == nil {
		fmt.Fprintf(os.Stderr, "Error: Failed to initialize database\n")
		os.Exit(1)
	}

	// Create database schema
	if err := createDBSchema(ctx, dbInstance); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating database schema: %v\n", err)
		os.Exit(1)
	}

	ebpfAgent := ebpf_agent.NewEBPFAgent("data/ebpf_spans.json")
	spans, err := ebpfAgent.GetSpans()
	if err != nil {
		fmt.Printf("Error loading spans: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Loaded %d spans\n", len(spans))

	p := processor.New(dbInstance)

	if err := p.Process(ctx, spans); err != nil {
		fmt.Fprintf(os.Stderr, "Error processing spans: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Processed spans successfully")
	
	apiBackend := api.New(dbInstance)

	// Test and print API results
	printAPIResults(ctx, apiBackend)
}

func createDBSchema(ctx context.Context, database *db.DB) error {
	// App Items Table
	schema := db.TableSchema{
		Name:       processor.TableAppItems,
		PrimaryKey: "id",
		Fields: []db.Field{
			{Name: "id", Type: db.FieldTypeString},
			{Name: "name", Type: db.FieldTypeString},
			{Name: "type", Type: db.FieldTypeString},
			{Name: "span_count", Type: db.FieldTypeInt}, // Required for Impact calculation
		},
	}

	if err := database.CreateTable(ctx, schema); err != nil {
		return fmt.Errorf("failed to create app_items table: %w", err)
	}

	// Connections Table
	schema = db.TableSchema{
		Name:       processor.TableConnections,
		PrimaryKey: "id",
		Fields: []db.Field{
			{Name: "id", Type: db.FieldTypeString},
			{Name: "source", Type: db.FieldTypeString},
			{Name: "destination", Type: db.FieldTypeString},
		},
	}
	if err := database.CreateTable(ctx, schema); err != nil {
		return fmt.Errorf("failed to create connections table: %w", err)
	}

	// Components Table (Endpoints, Queries, etc.)
	schema = db.TableSchema{
		Name:       processor.TableComponents,
		PrimaryKey: "id",
		Fields: []db.Field{
			{Name: "id", Type: db.FieldTypeString},
			{Name: "app_item_id", Type: db.FieldTypeString},
			{Name: "component_type", Type: db.FieldTypeString},
			{Name: "value", Type: db.FieldTypeString},
			{Name: "piis", Type: db.FieldTypeString},
		},
	}
	if err := database.CreateTable(ctx, schema); err != nil {
		return fmt.Errorf("failed to create components table: %w", err)
	}

	return nil
}

func printAPIResults(ctx context.Context, apiBackend *api.APIBackend) {
	// Test GetCatalog
	catalog, err := apiBackend.GetCatalog(ctx)
	printAPIResult("Catalog", catalog, err)

	// Test GetConnections
	connections, err := apiBackend.GetConnections(ctx)
	printAPIResult("Connections", connections, err)

	// Test GetBusinessImpact
	businessImpact, err := apiBackend.GetBusinessImpact(ctx)
	printAPIResult("Business Impact", businessImpact, err)
}

// printAPIResult prints the result of an API call as formatted JSON
func printAPIResult(name string, result interface{}, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error retrieving %s: %v\n", name, err)
		return
	}

	jsonData, marshalErr := json.MarshalIndent(result, "", "  ")
	if marshalErr != nil {
		fmt.Fprintf(os.Stderr, "Error marshaling %s to JSON: %v\n", name, marshalErr)
		return
	}

	fmt.Printf("%s:\n%s\n", name, jsonData)
}