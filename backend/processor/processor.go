package processor

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/alma/assignment/db"
	"github.com/alma/assignment/models"
	"github.com/alma/assignment/backend/utils"
)

const (
	// Table Names
	TableAppItems   = "app_items"
	TableComponents = "components"
	TableConnections = "connections"

	// EBPF Attribute Keys
	AttrSource      = "ebpf.source"
	AttrDestination = "ebpf.destination"
	AttrSpanType    = "ebpf.span.type"
	AttrDBQuery     = "ebpf.db.query"
	AttrDBQueryValues = "ebpf.db.query.values"
	AttrQueuePayload  = "ebpf.queue.payload"
	AttrHTTPPath    = "ebpf.http.path"
	AttrQueueTopic  = "ebpf.queue.topic"
	AttrHTTPBody    = "ebpf.http.req_body"
	AttrHTTPRespBody = "ebpf.http.resp_body"

	// Span Types
	SpanTypeNetwork = "NETWORK"
	SpanTypeQuery   = "QUERY"
	SpanTypeMessage = "MESSAGE"

	// App Item Types
	ItemTypeService  = "SERVICE"
	ItemTypeDatabase = "DATABASE"
	ItemTypeQueue    = "QUEUE"
	ItemTypeInternet = "INTERNET"

	// Component Types
	CompTypeEndpoint = "ENDPOINT"
	CompTypeQuery    = "QUERY"
	CompTypeQueue    = "QUEUE"
)

type SpanProcessor struct {
	db *db.DB
}

func New(database *db.DB) *SpanProcessor {
	return &SpanProcessor{db: database}
}

func (p *SpanProcessor) Process(ctx context.Context, rawSpans []models.RawSpan) error {
	appItemsMap := make(map[string]db.Record)
	connectionsMap := make(map[string]db.Record)
	componentsMap := make(map[string]db.Record)

	for _, span := range rawSpans {
		src := span.Attributes[AttrSource]
		dst := span.Attributes[AttrDestination]

		// Skip spans with missing required attributes
		if src == "" || dst == "" {
			fmt.Fprintf(os.Stderr, "Warning: Skipping span %s with empty source or destination (source: %q, destination: %q)\n", span.Id, src, dst)
			continue
		}
		
		sType := span.Attributes[AttrSpanType]

		p.collectAppUpdate(ctx, appItemsMap, src, sType, true)
		p.collectAppUpdate(ctx, appItemsMap, dst, sType, false)

		connID := fmt.Sprintf("%s_to_%s", src, dst)
		connectionsMap[connID] = db.Record{
			"id": connID, "source": src, "destination": dst,
		}

		p.collectComponentUpdate(ctx, componentsMap, dst, sType, span)
	}

	if err := p.db.UpsertBatch(ctx, TableAppItems, mapToSlice(appItemsMap)); err != nil {
		return fmt.Errorf("failed to upsert app_items: %w", err)
	}
	if err := p.db.UpsertBatch(ctx, TableConnections, mapToSlice(connectionsMap)); err != nil {
		return fmt.Errorf("failed to upsert connections: %w", err)
	}
	if err := p.db.UpsertBatch(ctx, TableComponents, mapToSlice(componentsMap)); err != nil {
		return fmt.Errorf("failed to upsert components: %w", err)
	}

	return nil
}

// updates the span count and app type within the batch
func (p *SpanProcessor) collectAppUpdate(ctx context.Context, appItemsMap map[string]db.Record, name, spanType string, isSource bool) {
	var spanCount int
	var currentType string

	// Check if we've already processed this app in the current batch
	if existing, ok := appItemsMap[name]; ok {
		spanCount = utils.GetInt(existing["span_count"])
		currentType = utils.GetString(existing["type"])
	} else {
		// Check if the app is already in the database (for historical data)
		dbRec, err := p.db.Get(ctx, TableAppItems, name)
		if err == nil && dbRec != nil {
			spanCount = utils.GetInt(dbRec["span_count"])
			currentType = utils.GetString(dbRec["type"])
		}
	}

	// Increment the counter for destinations (non-source)
	if !isSource {
		spanCount++
	}

	// Determine the app type if it's need an update
	if currentType == "" || currentType == ItemTypeService {
		currentType = p.resolveAppType(name, spanType, isSource)
	}

	appItemsMap[name] = db.Record{
		"id":         name,
		"name":       name,
		"type":       currentType,
		"span_count": spanCount,
	}
}

func (p *SpanProcessor) resolveAppType(name, spanType string, isSource bool) string {
	if isSource {
		if name == "internet" {
			return ItemTypeInternet
		}
		return ItemTypeService
	}

	// destionation app-type calculation
	switch spanType {
		case SpanTypeQuery:
			return ItemTypeDatabase
		case SpanTypeMessage:
			return ItemTypeQueue
		default:
			return ItemTypeService
	}
}


// identifies PIIs and merges them with the component's history within the batch
func (p *SpanProcessor) collectComponentUpdate(ctx context.Context, componentsMap map[string]db.Record, destination, spanType string, span models.RawSpan) {
	compType := p.resolveComponentType(spanType)
	compValue := p.extractComponentValue(compType, span)

	if compType == "" || compValue == "" {
		fmt.Fprintf(os.Stderr, "Warning: Skipping invalid component with empty type or value (type: %q, value: %q)\n", compType, compValue)
		return
	}

	componentID := fmt.Sprintf("%s_%s", destination, compValue)
	piiSet := make(map[models.PIIType]struct{})

	// Check if the component has already been updated in the current batch
	if existing, ok := componentsMap[componentID]; ok {
		if piis, ok := existing["piis"].([]models.PIIType); ok {
			for _, pii := range piis {
				piiSet[pii] = struct{}{}
			}
		}
	} else {
		// If not in the batch, check if it exists in the DB (for historical merge)
		dbRec, err := p.db.Get(ctx, TableComponents, componentID)
		if err == nil && dbRec != nil {
			if piis, ok := dbRec["piis"].([]models.PIIType); ok {
				for _, pii := range piis {
					piiSet[pii] = struct{}{}
				}
			}
		}
	}

	// Add PIIs from the current span
	for _, pii := range p.detectPII(span) {
		piiSet[pii] = struct{}{}
	}

	// Convert to slice
	mergedPIIs := make([]models.PIIType, 0, len(piiSet))
	for pii := range piiSet {
		mergedPIIs = append(mergedPIIs, pii)
	}

	componentsMap[componentID] = db.Record{
		"id":             componentID,
		"app_item_id":    destination,
		"component_type": compType,
		"value":          compValue,
		"piis":           mergedPIIs,
	}
}

// component type depends on the span type: NETWORK → ENDPOINT, MESSAGE → QUEUE, QUERY → QUERY
func (p *SpanProcessor) resolveComponentType(spanType string) string {
	switch spanType {
	case SpanTypeNetwork:
		return CompTypeEndpoint
	case SpanTypeMessage:
		return CompTypeQueue
	case SpanTypeQuery:
		return CompTypeQuery
	default:
		return ""
	}
}

func (p *SpanProcessor) extractComponentValue(compType string, span models.RawSpan) string {
	switch compType {
	case CompTypeQuery:
		return span.Attributes[AttrDBQuery]
	case CompTypeEndpoint:
		return span.Attributes[AttrHTTPPath]
	case CompTypeQueue:
		return span.Attributes[AttrQueueTopic]
	default:
		return ""
	}
}

func (p *SpanProcessor) detectPII(span models.RawSpan) []models.PIIType {
	piiMap := make(map[models.PIIType]bool)
	attributesToCheck := []string{AttrHTTPBody, AttrHTTPRespBody, AttrDBQuery, AttrQueuePayload}
	
	var allText strings.Builder
	for _, attrKey := range attributesToCheck {
		if val, ok := span.Attributes[attrKey]; ok && val != "" {
			allText.WriteString(val)
			allText.WriteString(" ")
		}
	}
	combinedText := strings.ToLower(allText.String())
	
	for _, piiType := range models.PIITypes {
		piiStr := strings.ToLower(string(piiType))
		if strings.Contains(combinedText, piiStr) {
			piiMap[piiType] = true
		}
	}
	
	res := make([]models.PIIType, 0, len(piiMap))
	for pt := range piiMap {
		res = append(res, pt)
	}
	return res
}

func mapToSlice(m map[string]db.Record) []db.Record {
	res := make([]db.Record, 0, len(m))
	for _, v := range m {
		res = append(res, v)
	}
	return res
}