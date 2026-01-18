package api

import (
	"context"
	"fmt"
	"os"
	"github.com/alma/assignment/db"
	"github.com/alma/assignment/models"
	"github.com/alma/assignment/backend/utils"
)

const (
	TableAppItems   = "app_items"
	TableComponents = "components"
	TableConnections = "connections"

	// Fields
	FieldID            = "id"
	FieldName          = "name"
	FieldType          = "type"
	FieldSource        = "source"
	FieldDestination   = "destination"
	FieldAppItemID     = "app_item_id"
	FieldComponentType = "component_type"
	FieldValue         = "value"
	FieldPIIs          = "piis"

	// Component types
	CompTypeEndpoint = "ENDPOINT"
	CompTypeQuery    = "QUERY"
	CompTypeQueue    = "QUEUE"
)

type APIBackend struct {
	db *db.DB
}

func New(database *db.DB) *APIBackend {
	return &APIBackend{db: database}
}

// GetCatalog retrieves app items and their components directly from the DB.
func (a *APIBackend) GetCatalog(ctx context.Context) ([]models.AppItem, error) {
	// Get App Items data from the database
	appRows, err := a.db.Select(ctx, TableAppItems).Execute(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to query app_items table: %w", err)
	}

	// retrieves all components from the DB into a map indexed by their AppItemID
	componentsMap, err := a.fetchComponentsMap(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch components: %w", err)
	}

	// Build the list of results
	result := make([]models.AppItem, 0)

	for _, row := range appRows {
		appName := utils.GetString(row[FieldName])
		
		// create components as an empty slice if not found
		components := checkEmptyComponents(componentsMap[appName])

		appItem := models.AppItem{
			Name:       appName,
			Type:       utils.GetString(row[FieldType]),
			Components: components,
		}
		result = append(result, appItem)
	}

	return result, nil
}

// GetConnections retrieves connections and attaches the destination's components.
func (a *APIBackend) GetConnections(ctx context.Context) ([]models.Connection, error) {
	// Get connections from the database
	connRows, err := a.db.Select(ctx, TableConnections).Execute(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to query connections table: %w", err)
	}

	// retrieves all components from the DB into a map indexed by their App Item ID
	componentsMap, err := a.fetchComponentsMap(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch components: %w", err)
	}

	// Build the list of results
	result := make([]models.Connection, 0)

	seen := make(map[string]bool) // keep track of unique connections to avoid duplicates

	for _, row := range connRows {
		src := utils.GetString(row[FieldSource])
		dst := utils.GetString(row[FieldDestination])
		
		// Skip invalid connections with empty source or destination
		if src == "" || dst == "" {
			fmt.Fprintf(os.Stderr, "Warning: Skipping invalid connection with empty source or destination (source: %q, destination: %q)\n", src, dst)
			continue
		}
		
		key := fmt.Sprintf("%s_to_%s", src, dst)
		if seen[key] {
			continue
		}
		seen[key] = true

		components := checkEmptyComponents(componentsMap[dst])
		connComponents := convertToConnectionComponents(components)

		conn := models.Connection{
			Source:      src,
			Destination: dst,
			Components:  connComponents,
		}
		result = append(result, conn)
	}

	return result, nil
}

func (a *APIBackend) GetBusinessImpact(ctx context.Context) ([]models.BusinessImpact, error) {
	appRows, err := a.db.Select(ctx, TableAppItems).Execute(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to query app_items table: %w", err)
	}
	componentsMap, err := a.fetchComponentsMap(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch components: %w", err)
	}

	// Get internet connections from the Connections DB (use it later for the exposure score)
	internetSource, err := a.db.Select(ctx, TableConnections).Where(FieldSource, "internet").Execute(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to query internet connections: %w", err)
	}
    
    // Calculate the total span count in the system (used for the traffic score)
    totalSpanCount := 0
    for _, row := range appRows {
        totalSpanCount += utils.GetInt(row["span_count"])
    }

    results := make([]models.BusinessImpact, 0)

    for _, row := range appRows {
        appName := utils.GetString(row[FieldName])
        components := checkEmptyComponents(componentsMap[appName])
        
        // Get the span count of the specific app
        appSpanCount := utils.GetInt(row["span_count"])

        // Calculate individual scores
        piiScore := calculatePIIScore(components)
        exposureScore := calculateExposureScore(appName, internetSource)
        trafficScore := calculateTrafficScore(appSpanCount, totalSpanCount)
        finalScore := calculateFinalScore(piiScore, trafficScore, exposureScore)

        // Build the result object
        results = append(results, models.BusinessImpact{
            Name:  appName,
            Score: finalScore,
            Breakdown: models.ImpactBreakdown{
                PIIScore:      piiScore,
                TrafficScore:  trafficScore,
                ExposureScore: exposureScore,
            },
            RiskLevel: calculateRiskLevel(finalScore),
        })
    }
    return results, nil
}

// --- Helper Functions

func (a *APIBackend) fetchComponentsMap(ctx context.Context) (map[string][]models.Component, error) {
	compRows, err := a.db.Select(ctx, TableComponents).Execute(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to query components table: %w", err)
	}

	componentsMap := make(map[string][]models.Component)
	for _, row := range compRows {
		appID := utils.GetString(row[FieldAppItemID])
		if appID == "" {
			continue
		}

		component := rowToComponent(row)
		componentsMap[appID] = append(componentsMap[appID], component)
	}
	return componentsMap, nil
}

func rowToComponent(row map[string]any) models.Component {
	compType := utils.GetString(row[FieldComponentType])
	val := utils.GetString(row[FieldValue])

	c := models.Component{
		ComponentType: compType,
		PIIs:          []models.PIIType{},
	}

	switch compType {
	case CompTypeEndpoint:
		c.Path = val
	case CompTypeQuery:
		c.Query = val
	case CompTypeQueue:
		c.Topic = val
	}

	if piis, ok := row[FieldPIIs].([]models.PIIType); ok {
		c.PIIs = piis
	}

	return c
}

// returns an empty slice if the components are nil, otherwise returns the components
func checkEmptyComponents(components []models.Component) []models.Component {
	if components == nil {
		return []models.Component{}
	}
	return components
}

// convertToConnectionComponents converts []Component to []ConnectionComponent (without PIIs)
func convertToConnectionComponents(components []models.Component) []models.ConnectionComponent {
	result := make([]models.ConnectionComponent, 0, len(components))
	for _, comp := range components {
		connComp := models.ConnectionComponent{
			ComponentType: comp.ComponentType,
			Path: comp.Path,
			Query: comp.Query,
			Topic: comp.Topic,
		}
		result = append(result, connComp)
	}
	return result
}

// calculatePIIScore calculates the PII score based on unique PII types found in components.
func calculatePIIScore(components []models.Component) float64 {
	uniquePIIs := make(map[models.PIIType]struct{})
	for _, comp := range components {
		for _, pii := range comp.PIIs {
			uniquePIIs[pii] = struct{}{}
		}
	}
	return float64(utils.Min(100, len(uniquePIIs)*15))
}

// checks if the app is exposed to the internet. Returns 100 if exposed, 0 otherwise.
func calculateExposureScore(appName string, internetSource []db.Record) float64 {
	for _, conn := range internetSource {
		if utils.GetString(conn[FieldDestination]) == appName {
			return 100.0
		}
	}
	return 0.0
}

// Traffic_Score = (service_span_count / total_span_count_in_system) × 100
func calculateTrafficScore(appSpanCount, totalSpanCount int) float64 {
	if totalSpanCount == 0 {
		return 0.0
	}
	return (float64(appSpanCount) / float64(totalSpanCount)) * 100
}

// BusinessImpactScore = (PII_Score × 0.4) + (Traffic_Score × 0.3) + (Exposure_Score × 0.3)
func calculateFinalScore(piiScore, trafficScore, exposureScore float64) float64 {
	return (piiScore * 0.4) + (trafficScore * 0.3) + (exposureScore * 0.3)
}

func calculateRiskLevel(score float64) string {
	switch {
		case score >= 70:
			return "CRITICAL"
		case score >= 50:
			return "HIGH"
		case score >= 25:
			return "MEDIUM"
		default:
			return "LOW"
	}
}
