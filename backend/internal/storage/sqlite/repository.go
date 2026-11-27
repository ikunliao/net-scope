package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ikunliao/net-scope/backend/internal/flow"
	"github.com/ikunliao/net-scope/backend/internal/ingestion"
	"github.com/ikunliao/net-scope/backend/internal/storage/body"
)

type FlowObserver interface {
	FlowCreated(context.Context, ingestion.Envelope)
}

type Repository struct {
	database *sql.DB
	bodies   *body.Store
	observer FlowObserver
}

func NewRepository(database *sql.DB, bodies *body.Store) *Repository {
	return &Repository{database: database, bodies: bodies}
}

func (repository *Repository) SetFlowObserver(observer FlowObserver) {
	repository.observer = observer
}

func (repository *Repository) Accept(ctx context.Context, envelope ingestion.Envelope) (ingestion.Result, error) {
	canonical, err := json.Marshal(envelope)
	if err != nil {
		return ingestion.Result{}, err
	}
	digest := sha256.Sum256(canonical)
	now := time.Now().UTC()
	tx, err := repository.database.BeginTx(ctx, nil)
	if err != nil {
		return ingestion.Result{}, err
	}
	defer tx.Rollback()

	currentPhase, currentRank, terminalPhase, exists, err := getStoredState(ctx, tx, envelope.ID)
	if err != nil {
		return ingestion.Result{}, err
	}
	if exists {
		if err := checkIdentity(ctx, tx, envelope); err != nil {
			return ingestion.Result{}, err
		}
		var previous []byte
		err := tx.QueryRowContext(ctx, "SELECT digest FROM flow_events WHERE flow_id = ? AND phase = ?", envelope.ID, envelope.Phase).Scan(&previous)
		if err == nil {
			if string(previous) == string(digest[:]) {
				return ingestion.Result{Duplicate: true, CurrentPhase: ingestion.Phase(currentPhase)}, nil
			}
			return ingestion.Result{}, fmt.Errorf("%w: phase %s was already accepted with different content", ingestion.ErrConflict, envelope.Phase)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return ingestion.Result{}, err
		}
		if terminalPhase.Valid && isTerminal(envelope.Phase) && terminalPhase.String != string(envelope.Phase) {
			return ingestion.Result{}, fmt.Errorf("%w: terminal phase is already %s", ingestion.ErrConflict, terminalPhase.String)
		}
	}

	newRank := phaseRank(envelope.Phase)
	becomesCurrent := !exists || newRank > currentRank
	staged, err := repository.stageBodies(envelope, becomesCurrent)
	if err != nil {
		return ingestion.Result{}, err
	}
	for _, item := range staged {
		defer repository.bodies.Abort(item)
	}

	if !exists {
		if err := insertFlow(ctx, tx, envelope, newRank, now); err != nil {
			return ingestion.Result{}, err
		}
		currentPhase, currentRank = string(envelope.Phase), newRank
	} else if becomesCurrent {
		if err := updateFlow(ctx, tx, envelope, newRank, now); err != nil {
			return ingestion.Result{}, err
		}
		currentPhase, currentRank = string(envelope.Phase), newRank
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO flow_events(flow_id, phase, digest, received_at) VALUES (?, ?, ?, ?)", envelope.ID, envelope.Phase, digest[:], formatTime(now)); err != nil {
		return ingestion.Result{}, err
	}
	if becomesCurrent {
		if err := upsertBodyMetadata(ctx, tx, envelope, staged); err != nil {
			return ingestion.Result{}, err
		}
	}
	committed := make([]body.StagedBody, 0, len(staged))
	for _, item := range staged {
		if err := repository.bodies.Commit(item); err != nil {
			for _, previous := range committed {
				repository.bodies.RemoveCommitted(previous)
			}
			return ingestion.Result{}, err
		}
		committed = append(committed, item)
	}
	if err := tx.Commit(); err != nil {
		for _, item := range committed {
			repository.bodies.RemoveCommitted(item)
		}
		return ingestion.Result{}, err
	}
	if !exists && repository.observer != nil {
		repository.observer.FlowCreated(ctx, envelope)
	}
	return ingestion.Result{CurrentPhase: ingestion.Phase(currentPhase)}, nil
}

func (repository *Repository) stageBodies(envelope ingestion.Envelope, enabled bool) ([]body.StagedBody, error) {
	if !enabled || (envelope.Phase != ingestion.PhaseCompleted && envelope.Phase != ingestion.PhaseError) {
		return nil, nil
	}
	startedAt := time.Time{}
	if envelope.Timing.StartedAt != nil {
		startedAt = *envelope.Timing.StartedAt
	}
	var staged []body.StagedBody
	items := []struct {
		direction string
		metadata  *ingestion.BodyMetadata
	}{
		{"request", envelope.Request.Body},
	}
	if envelope.Response != nil {
		items = append(items, struct {
			direction string
			metadata  *ingestion.BodyMetadata
		}{"response", envelope.Response.Body})
	}
	for _, item := range items {
		if item.metadata == nil || item.metadata.ContentBase64 == nil {
			continue
		}
		file, err := repository.bodies.StageBase64(envelope.ID, item.direction, *item.metadata.ContentBase64, startedAt)
		if err != nil {
			for _, previous := range staged {
				repository.bodies.Abort(previous)
			}
			return nil, err
		}
		staged = append(staged, file)
	}
	return staged, nil
}

func getStoredState(ctx context.Context, tx *sql.Tx, id string) (string, int, sql.NullString, bool, error) {
	var phase string
	var rank int
	var terminal sql.NullString
	err := tx.QueryRowContext(ctx, "SELECT current_phase, phase_rank, terminal_phase FROM flows WHERE id = ?", id).Scan(&phase, &rank, &terminal)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, sql.NullString{}, false, nil
	}
	return phase, rank, terminal, true, err
}

func checkIdentity(ctx context.Context, tx *sql.Tx, envelope ingestion.Envelope) error {
	var connectionID, clientIP, method, requestURL string
	if err := tx.QueryRowContext(ctx, "SELECT connection_id, client_ip, method, url FROM flows WHERE id = ?", envelope.ID).Scan(&connectionID, &clientIP, &method, &requestURL); err != nil {
		return err
	}
	if connectionID != envelope.ConnectionID || clientIP != envelope.ClientIP || method != envelope.Request.Method || requestURL != envelope.Request.URL {
		return fmt.Errorf("%w: immutable Flow identity changed", ingestion.ErrConflict)
	}
	return nil
}

func insertFlow(ctx context.Context, tx *sql.Tx, envelope ingestion.Envelope, rank int, now time.Time) error {
	values := flowValues(envelope, now)
	_, err := tx.ExecContext(ctx, `INSERT INTO flows (id,schema_version,current_phase,phase_rank,terminal_phase,connection_id,device_mac,device_ip,client_ip,client_port,server_ip,server_port,method,url,host,path,protocol,status_code,content_type,request_headers_json,request_query_json,response_headers_json,request_size,response_size,duration_ms,started_at,completed_at,sort_time,error,received_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		envelope.ID, envelope.SchemaVersion, envelope.Phase, rank, terminal(envelope.Phase), envelope.ConnectionID, values.deviceMAC, values.deviceIP, envelope.ClientIP, envelope.ClientPort, nullable(envelope.ServerIP), nullableInt(envelope.ServerPort), envelope.Request.Method, envelope.Request.URL, envelope.Request.Host, envelope.Request.Path, envelope.Request.HTTPVersion, values.statusCode, values.contentType, values.requestHeaders, values.requestQuery, values.responseHeaders, envelope.Request.Body.Size, values.responseSize, values.durationMS, values.startedAt, values.completedAt, values.sortTime, envelope.Error, formatTime(now), formatTime(now))
	return err
}

func updateFlow(ctx context.Context, tx *sql.Tx, envelope ingestion.Envelope, rank int, now time.Time) error {
	values := flowValues(envelope, now)
	_, err := tx.ExecContext(ctx, `UPDATE flows SET current_phase=?,phase_rank=?,terminal_phase=?,device_mac=?,device_ip=?,server_ip=?,server_port=?,host=?,path=?,protocol=?,status_code=?,content_type=?,request_headers_json=?,request_query_json=?,response_headers_json=?,request_size=?,response_size=?,duration_ms=?,started_at=?,completed_at=?,sort_time=?,error=?,updated_at=? WHERE id=?`,
		envelope.Phase, rank, terminal(envelope.Phase), values.deviceMAC, values.deviceIP, nullable(envelope.ServerIP), nullableInt(envelope.ServerPort), envelope.Request.Host, envelope.Request.Path, envelope.Request.HTTPVersion, values.statusCode, values.contentType, values.requestHeaders, values.requestQuery, values.responseHeaders, envelope.Request.Body.Size, values.responseSize, values.durationMS, values.startedAt, values.completedAt, values.sortTime, envelope.Error, formatTime(now), envelope.ID)
	return err
}

type extractedValues struct {
	deviceMAC, deviceIP, statusCode, contentType, responseHeaders, responseSize, durationMS, startedAt, completedAt any
	requestHeaders, requestQuery, sortTime                                                                          string
}

func flowValues(envelope ingestion.Envelope, now time.Time) extractedValues {
	values := extractedValues{requestHeaders: marshalJSON(envelope.Request.Headers), requestQuery: marshalJSON(envelope.Request.Query), sortTime: formatTime(now)}
	if envelope.Device != nil {
		values.deviceMAC = envelope.Device.MAC
		values.deviceIP = envelope.Device.IP
	}
	if envelope.Response != nil {
		values.statusCode = envelope.Response.StatusCode
		values.responseHeaders = marshalJSON(envelope.Response.Headers)
		values.responseSize = envelope.Response.Body.Size
		if envelope.Response.Body.ContentType != "" {
			values.contentType = envelope.Response.Body.ContentType
		}
	}
	if values.contentType == nil && envelope.Request.Body.ContentType != "" {
		values.contentType = envelope.Request.Body.ContentType
	}
	if envelope.Timing.DurationMS != nil {
		values.durationMS = *envelope.Timing.DurationMS
	}
	if envelope.Timing.StartedAt != nil {
		values.startedAt = formatTime(*envelope.Timing.StartedAt)
		values.sortTime = formatTime(*envelope.Timing.StartedAt)
	}
	if envelope.Timing.CompletedAt != nil {
		values.completedAt = formatTime(*envelope.Timing.CompletedAt)
	}
	return values
}

func upsertBodyMetadata(ctx context.Context, tx *sql.Tx, envelope ingestion.Envelope, staged []body.StagedBody) error {
	keys := map[string]string{}
	for _, item := range staged {
		if strings.HasSuffix(item.StorageKey, "request.body") {
			keys["request"] = item.StorageKey
		} else {
			keys["response"] = item.StorageKey
		}
	}
	items := []struct {
		direction string
		metadata  *ingestion.BodyMetadata
	}{{"request", envelope.Request.Body}}
	if envelope.Response != nil {
		items = append(items, struct {
			direction string
			metadata  *ingestion.BodyMetadata
		}{"response", envelope.Response.Body})
	}
	for _, item := range items {
		if item.metadata == nil {
			continue
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO flow_bodies(flow_id,direction,size,captured_size,content_type,truncated,omitted_for_safety,storage_key) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(flow_id,direction) DO UPDATE SET size=excluded.size,captured_size=excluded.captured_size,content_type=excluded.content_type,truncated=excluded.truncated,omitted_for_safety=excluded.omitted_for_safety,storage_key=excluded.storage_key`, envelope.ID, item.direction, item.metadata.Size, item.metadata.CapturedSize, item.metadata.ContentType, item.metadata.Truncated, item.metadata.OmittedForSafety, nullable(keys[item.direction]))
		if err != nil {
			return err
		}
	}
	return nil
}

const summaryColumns = `id,device_mac,COALESCE(device_ip,''),client_ip,method,url,host,path,status_code,content_type,request_size,response_size,duration_ms,started_at,completed_at,protocol,current_phase,error,sort_time`

func (repository *Repository) GetSummary(ctx context.Context, id string) (flow.Summary, error) {
	item, _, err := scanSummary(repository.database.QueryRowContext(ctx, "SELECT "+summaryColumns+" FROM flows WHERE id = ?", id))
	return item, err
}

func (repository *Repository) List(ctx context.Context, filter flow.Filter) (flow.Page, error) {
	if filter.Limit < 1 || filter.Limit > 200 {
		return flow.Page{}, errors.New("limit must be between 1 and 200")
	}
	clauses := []string{"1=1"}
	arguments := make([]any, 0)
	if filter.DeviceMAC != "" {
		clauses = append(clauses, "device_mac = ?")
		arguments = append(arguments, filter.DeviceMAC)
	}
	if filter.Method != "" {
		clauses = append(clauses, "method = ?")
		arguments = append(arguments, filter.Method)
	}
	if filter.StatusClass != 0 {
		clauses = append(clauses, "status_code >= ? AND status_code < ?")
		arguments = append(arguments, filter.StatusClass*100, (filter.StatusClass+1)*100)
	}
	if filter.Host != "" {
		clauses = append(clauses, "host = ?")
		arguments = append(arguments, filter.Host)
	}
	if filter.From != nil {
		clauses = append(clauses, "started_at >= ?")
		arguments = append(arguments, formatTime(*filter.From))
	}
	if filter.To != nil {
		clauses = append(clauses, "started_at <= ?")
		arguments = append(arguments, formatTime(*filter.To))
	}
	if filter.Cursor != "" {
		sortTime, id, err := decodeCursor(filter.Cursor)
		if err != nil {
			return flow.Page{}, fmt.Errorf("%w: %v", flow.ErrInvalidCursor, err)
		}
		clauses = append(clauses, "(sort_time < ? OR (sort_time = ? AND id < ?))")
		arguments = append(arguments, sortTime, sortTime, id)
	}
	arguments = append(arguments, filter.Limit+1)
	query := "SELECT " + summaryColumns + " FROM flows WHERE " + strings.Join(clauses, " AND ") + " ORDER BY sort_time DESC,id DESC LIMIT ?"
	rows, err := repository.database.QueryContext(ctx, query, arguments...)
	if err != nil {
		return flow.Page{}, err
	}
	defer rows.Close()
	items := make([]flow.Summary, 0, filter.Limit+1)
	sortTimes := make([]string, 0, filter.Limit+1)
	for rows.Next() {
		item, sortTime, err := scanSummary(rows)
		if err != nil {
			return flow.Page{}, err
		}
		items = append(items, item)
		sortTimes = append(sortTimes, sortTime)
	}
	if err := rows.Err(); err != nil {
		return flow.Page{}, err
	}
	page := flow.Page{Items: items}
	if len(items) > filter.Limit {
		page.HasMore = true
		items = items[:filter.Limit]
		sortTimes = sortTimes[:filter.Limit]
		page.Items = items
		next := encodeCursor(sortTimes[len(sortTimes)-1], items[len(items)-1].ID)
		page.NextCursor = &next
	}
	return page, nil
}

func (repository *Repository) Get(ctx context.Context, id string) (flow.Detail, error) {
	row := repository.database.QueryRowContext(ctx, "SELECT "+summaryColumns+",request_headers_json,request_query_json,response_headers_json FROM flows WHERE id = ?", id)
	summary, _, requestHeaders, requestQuery, responseHeaders, err := scanDetailRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return flow.Detail{}, flow.ErrNotFound
	}
	if err != nil {
		return flow.Detail{}, err
	}
	detail := flow.Detail{Summary: summary, Request: flow.RequestMessage{Headers: decodeMap(requestHeaders), Query: decodeMap(requestQuery)}}
	if responseHeaders.Valid {
		detail.Response = &flow.ResponseMessage{Headers: decodeMap(responseHeaders.String), DurationMS: summary.DurationMS}
	}
	rows, err := repository.database.QueryContext(ctx, "SELECT direction,size,content_type,truncated,omitted_for_safety,storage_key FROM flow_bodies WHERE flow_id = ?", id)
	if err != nil {
		return flow.Detail{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var direction, contentType string
		var size int64
		var truncated, omitted bool
		var key sql.NullString
		if err := rows.Scan(&direction, &size, &contentType, &truncated, &omitted, &key); err != nil {
			return flow.Detail{}, err
		}
		bodyValue, err := repository.readBody(key, size, contentType, truncated, omitted)
		if err != nil {
			return flow.Detail{}, err
		}
		if direction == "request" {
			detail.Request.Body = &bodyValue
		} else if detail.Response != nil {
			detail.Response.Body = &bodyValue
		}
	}
	return detail, rows.Err()
}

func (repository *Repository) readBody(key sql.NullString, size int64, contentType string, truncated, omitted bool) (flow.Body, error) {
	result := flow.Body{Encoding: "omitted", Truncated: truncated, Size: size}
	if omitted || !key.Valid {
		return result, nil
	}
	content, err := repository.bodies.Read(key.String)
	if err != nil {
		return flow.Body{}, fmt.Errorf("read stored Body: %w", err)
	}
	if isTextContent(contentType) && utf8.Valid(content) {
		value := string(content)
		result.Encoding = "utf8"
		result.Value = &value
	} else {
		value := base64.StdEncoding.EncodeToString(content)
		result.Encoding = "base64"
		result.Value = &value
	}
	return result, nil
}

func isTextContent(contentType string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	return strings.HasPrefix(mediaType, "text/") ||
		mediaType == "application/json" || strings.HasSuffix(mediaType, "+json") ||
		mediaType == "application/xml" || strings.HasSuffix(mediaType, "+xml") ||
		mediaType == "application/x-www-form-urlencoded" || mediaType == "application/javascript"
}

func (repository *Repository) Delete(ctx context.Context, id string) error {
	var exists int
	if err := repository.database.QueryRowContext(ctx, "SELECT COUNT(*) FROM flows WHERE id = ?", id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return flow.ErrNotFound
	}
	var key sql.NullString
	err := repository.database.QueryRowContext(ctx, "SELECT storage_key FROM flow_bodies WHERE flow_id = ? AND storage_key IS NOT NULL LIMIT 1", id).Scan(&key)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var quarantined body.QuarantinedFlow
	if key.Valid {
		quarantined, err = repository.bodies.QuarantineFlow(key.String)
		if err != nil {
			return err
		}
	}
	tx, err := repository.database.BeginTx(ctx, nil)
	if err != nil {
		_ = repository.bodies.RestoreFlow(quarantined)
		return err
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM flows WHERE id = ?", id)
	if err != nil {
		tx.Rollback()
		_ = repository.bodies.RestoreFlow(quarantined)
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		tx.Rollback()
		_ = repository.bodies.RestoreFlow(quarantined)
		return flow.ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		_ = repository.bodies.RestoreFlow(quarantined)
		return err
	}
	if err := repository.bodies.PurgeFlow(quarantined); err != nil {
		return fmt.Errorf("Flow deleted but Body cleanup failed: %w", err)
	}
	return nil
}

type rowScanner interface{ Scan(...any) error }

func scanSummary(scanner rowScanner) (flow.Summary, string, error) {
	var item flow.Summary
	var deviceMAC, statusContent sql.NullString
	var statusCode sql.NullInt64
	var responseSize, duration sql.NullInt64
	var started, completed sql.NullString
	var errorText sql.NullString
	var sortTime string
	err := scanner.Scan(&item.ID, &deviceMAC, &item.DeviceIP, &item.ClientIP, &item.Method, &item.URL, &item.Host, &item.Path, &statusCode, &statusContent, &item.RequestSize, &responseSize, &duration, &started, &completed, &item.Protocol, &item.Phase, &errorText, &sortTime)
	if err != nil {
		return flow.Summary{}, "", err
	}
	if deviceMAC.Valid {
		item.DeviceMAC = &deviceMAC.String
	}
	if statusCode.Valid {
		v := int(statusCode.Int64)
		item.StatusCode = &v
	}
	if statusContent.Valid {
		item.ContentType = &statusContent.String
	}
	if responseSize.Valid {
		item.ResponseSize = &responseSize.Int64
	}
	if duration.Valid {
		item.DurationMS = &duration.Int64
	}
	item.StartedAt = parseTime(started)
	item.CompletedAt = parseTime(completed)
	if errorText.Valid {
		item.Error = &errorText.String
	}
	return item, sortTime, nil
}
func scanDetailRow(scanner rowScanner) (flow.Summary, string, string, string, sql.NullString, error) {
	var item flow.Summary
	var deviceMAC, contentType sql.NullString
	var statusCode, responseSize, duration sql.NullInt64
	var started, completed, errorText sql.NullString
	var sortTime, requestHeaders, requestQuery string
	var responseHeaders sql.NullString
	err := scanner.Scan(&item.ID, &deviceMAC, &item.DeviceIP, &item.ClientIP, &item.Method, &item.URL, &item.Host, &item.Path, &statusCode, &contentType, &item.RequestSize, &responseSize, &duration, &started, &completed, &item.Protocol, &item.Phase, &errorText, &sortTime, &requestHeaders, &requestQuery, &responseHeaders)
	if err != nil {
		return flow.Summary{}, "", "", "", sql.NullString{}, err
	}
	if deviceMAC.Valid {
		item.DeviceMAC = &deviceMAC.String
	}
	if statusCode.Valid {
		v := int(statusCode.Int64)
		item.StatusCode = &v
	}
	if contentType.Valid {
		item.ContentType = &contentType.String
	}
	if responseSize.Valid {
		item.ResponseSize = &responseSize.Int64
	}
	if duration.Valid {
		item.DurationMS = &duration.Int64
	}
	item.StartedAt = parseTime(started)
	item.CompletedAt = parseTime(completed)
	if errorText.Valid {
		item.Error = &errorText.String
	}
	return item, sortTime, requestHeaders, requestQuery, responseHeaders, nil
}
func parseTime(value sql.NullString) *time.Time {
	if !value.Valid {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value.String)
	if err != nil {
		return nil
	}
	return &parsed
}
func decodeMap(value string) map[string]json.RawMessage {
	result := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(value), &result)
	return result
}

func phaseRank(phase ingestion.Phase) int {
	switch phase {
	case ingestion.PhaseCreated:
		return 1
	case ingestion.PhaseUpdated:
		return 2
	case ingestion.PhaseCompleted, ingestion.PhaseError:
		return 3
	}
	return 0
}
func isTerminal(phase ingestion.Phase) bool {
	return phase == ingestion.PhaseCompleted || phase == ingestion.PhaseError
}
func terminal(phase ingestion.Phase) any {
	if isTerminal(phase) {
		return string(phase)
	}
	return nil
}
func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}
func nullableInt(value int) any {
	if value == 0 {
		return nil
	}
	return value
}
func marshalJSON(value any) string      { encoded, _ := json.Marshal(value); return string(encoded) }
func formatTime(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

func encodeCursor(sortTime, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(sortTime + "\n" + id))
}
func decodeCursor(cursor string) (string, string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return "", "", err
	}
	parts := strings.SplitN(string(decoded), "\n", 2)
	if len(parts) != 2 {
		return "", "", errors.New("invalid cursor")
	}
	if _, err := time.Parse(time.RFC3339Nano, parts[0]); err != nil {
		return "", "", err
	}
	return parts[0], parts[1], nil
}
