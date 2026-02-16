package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/sync/errgroup"
)

// StepStatus represents the execution state of a step
type StepStatus string

const (
	StatusPending   StepStatus = "PENDING"
	StatusRunning   StepStatus = "RUNNING"
	StatusCompleted StepStatus = "COMPLETED"
	StatusFailed    StepStatus = "FAILED"
)

// StepRecord represents a persisted step execution
type StepRecord struct {
	WorkflowID string
	StepKey    string
	Status     StepStatus
	Output     string
	Error      string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Context is the durable execution context that tracks workflow state
type Context struct {
	workflowID      string
	db              *sql.DB
	sequenceCounter atomic.Int64
	mu              sync.Mutex
	ctx             context.Context
	errGroup        *errgroup.Group
	errGroupCtx     context.Context
}

// NewContext creates a new durable execution context
func NewContext(ctx context.Context, workflowID string, dbPath string) (*Context, error) {
	db, err := sql.Open("sqlite3", dbPath+"?_busy_timeout=5000&_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Enable Write-Ahead Logging for better concurrency
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return nil, fmt.Errorf("failed to enable WAL: %w", err)
	}

	// Create the steps table if it doesn't exist
	if err := initDatabase(db); err != nil {
		db.Close()
		return nil, err
	}

	g, gctx := errgroup.WithContext(ctx)

	return &Context{
		workflowID:  workflowID,
		db:          db,
		ctx:         ctx,
		errGroup:    g,
		errGroupCtx: gctx,
	}, nil
}

// initDatabase creates the necessary tables
func initDatabase(db *sql.DB) error {
	query := `
	CREATE TABLE IF NOT EXISTS steps (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		workflow_id TEXT NOT NULL,
		step_key TEXT NOT NULL,
		status TEXT NOT NULL,
		output TEXT,
		error TEXT,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(workflow_id, step_key)
	);
	CREATE INDEX IF NOT EXISTS idx_workflow_step ON steps(workflow_id, step_key);
	`

	_, err := db.Exec(query)
	return err
}

// generateStepKey creates a unique step key combining ID and sequence number
func (c *Context) generateStepKey(id string) string {
	seq := c.sequenceCounter.Add(1)
	return fmt.Sprintf("%s_%d", id, seq)
}

// generateAutoStepKey generates a step key automatically from the call stack
func (c *Context) generateAutoStepKey() string {
	pc, file, line, ok := runtime.Caller(2)
	if !ok {
		seq := c.sequenceCounter.Add(1)
		return fmt.Sprintf("auto_%d", seq)
	}

	fn := runtime.FuncForPC(pc)
	funcName := "unknown"
	if fn != nil {
		funcName = fn.Name()
	}

	seq := c.sequenceCounter.Add(1)
	return fmt.Sprintf("%s:%d:%s_%d", file, line, funcName, seq)
}

// Step executes a function with durability guarantees
// It checks if the step has been executed before and returns cached result if available
func Step[T any](c *Context, id string, fn func() (T, error)) (T, error) {
	var zero T

	stepKey := c.generateStepKey(id)

	// Check if step has been executed before
	record, err := c.getStepRecord(stepKey)
	if err != nil && err != sql.ErrNoRows {
		return zero, fmt.Errorf("failed to check step record: %w", err)
	}

	// If step was completed before, return cached result
	if record != nil && record.Status == StatusCompleted {
		var result T
		if err := json.Unmarshal([]byte(record.Output), &result); err != nil {
			return zero, fmt.Errorf("failed to unmarshal cached result: %w", err)
		}
		fmt.Printf("✓ Skipping completed step: %s (key: %s)\n", id, stepKey)
		return result, nil
	}

	// If step failed before, we can retry it
	if record != nil && record.Status == StatusFailed {
		fmt.Printf("⟳ Retrying failed step: %s (key: %s)\n", id, stepKey)
	} else {
		fmt.Printf("▶ Executing step: %s (key: %s)\n", id, stepKey)
	}

	// Mark step as running
	if err := c.markStepRunning(stepKey); err != nil {
		return zero, fmt.Errorf("failed to mark step as running: %w", err)
	}

	// Execute the function
	result, err := fn()
	if err != nil {
		// Mark step as failed
		if markErr := c.markStepFailed(stepKey, err.Error()); markErr != nil {
			return zero, fmt.Errorf("step failed and failed to mark as failed: %w (original error: %v)", markErr, err)
		}
		return zero, fmt.Errorf("step %s failed: %w", id, err)
	}

	// Serialize and store the result
	output, err := json.Marshal(result)
	if err != nil {
		return zero, fmt.Errorf("failed to marshal step result: %w", err)
	}

	if err := c.markStepCompleted(stepKey, string(output)); err != nil {
		return zero, fmt.Errorf("failed to mark step as completed: %w", err)
	}

	fmt.Printf("✓ Completed step: %s (key: %s)\n", id, stepKey)
	return result, nil
}

// AutoStep is like Step but automatically generates step IDs from the call stack
func AutoStep[T any](c *Context, fn func() (T, error)) (T, error) {
	var zero T

	stepKey := c.generateAutoStepKey()

	// Check if step has been executed before
	record, err := c.getStepRecord(stepKey)
	if err != nil && err != sql.ErrNoRows {
		return zero, fmt.Errorf("failed to check step record: %w", err)
	}

	// If step was completed before, return cached result
	if record != nil && record.Status == StatusCompleted {
		var result T
		if err := json.Unmarshal([]byte(record.Output), &result); err != nil {
			return zero, fmt.Errorf("failed to unmarshal cached result: %w", err)
		}
		fmt.Printf("✓ Skipping completed auto step (key: %s)\n", stepKey)
		return result, nil
	}

	// If step failed before, we can retry it
	if record != nil && record.Status == StatusFailed {
		fmt.Printf("⟳ Retrying failed auto step (key: %s)\n", stepKey)
	} else {
		fmt.Printf("▶ Executing auto step (key: %s)\n", stepKey)
	}

	// Mark step as running
	if err := c.markStepRunning(stepKey); err != nil {
		return zero, fmt.Errorf("failed to mark step as running: %w", err)
	}

	// Execute the function
	result, err := fn()
	if err != nil {
		// Mark step as failed
		if markErr := c.markStepFailed(stepKey, err.Error()); markErr != nil {
			return zero, fmt.Errorf("step failed and failed to mark as failed: %w (original error: %v)", markErr, err)
		}
		return zero, fmt.Errorf("auto step failed: %w", err)
	}

	// Serialize and store the result
	output, err := json.Marshal(result)
	if err != nil {
		return zero, fmt.Errorf("failed to marshal step result: %w", err)
	}

	if err := c.markStepCompleted(stepKey, string(output)); err != nil {
		return zero, fmt.Errorf("failed to mark step as completed: %w", err)
	}

	fmt.Printf("✓ Completed auto step (key: %s)\n", stepKey)
	return result, nil
}

// Parallel executes multiple steps concurrently using errgroup
func (c *Context) Parallel(fns ...func() error) error {
	for _, fn := range fns {
		fn := fn // capture loop variable
		c.errGroup.Go(fn)
	}
	return c.errGroup.Wait()
}

// getStepRecord retrieves a step record from the database
func (c *Context) getStepRecord(stepKey string) (*StepRecord, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	query := `
		SELECT workflow_id, step_key, status, output, error, created_at, updated_at
		FROM steps
		WHERE workflow_id = ? AND step_key = ?
	`

	var record StepRecord
	err := c.db.QueryRow(query, c.workflowID, stepKey).Scan(
		&record.WorkflowID,
		&record.StepKey,
		&record.Status,
		&record.Output,
		&record.Error,
		&record.CreatedAt,
		&record.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}

	if err != nil {
		return nil, err
	}

	return &record, nil
}

// markStepRunning marks a step as running
func (c *Context) markStepRunning(stepKey string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	query := `
		INSERT INTO steps (workflow_id, step_key, status, updated_at)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(workflow_id, step_key)
		DO UPDATE SET status = ?, updated_at = CURRENT_TIMESTAMP
	`

	_, err := c.db.Exec(query, c.workflowID, stepKey, StatusRunning, StatusRunning)
	return err
}

// markStepCompleted marks a step as completed with its output
func (c *Context) markStepCompleted(stepKey string, output string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	query := `
		INSERT INTO steps (workflow_id, step_key, status, output, updated_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(workflow_id, step_key)
		DO UPDATE SET status = ?, output = ?, error = NULL, updated_at = CURRENT_TIMESTAMP
	`

	_, err := c.db.Exec(query, c.workflowID, stepKey, StatusCompleted, output, StatusCompleted, output)
	return err
}

// markStepFailed marks a step as failed with error message
func (c *Context) markStepFailed(stepKey string, errMsg string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	query := `
		INSERT INTO steps (workflow_id, step_key, status, error, updated_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(workflow_id, step_key)
		DO UPDATE SET status = ?, error = ?, updated_at = CURRENT_TIMESTAMP
	`

	_, err := c.db.Exec(query, c.workflowID, stepKey, StatusFailed, errMsg, StatusFailed, errMsg)
	return err
}

// Close closes the database connection
func (c *Context) Close() error {
	return c.db.Close()
}

// GetWorkflowStatus returns the current status of all steps in the workflow
func (c *Context) GetWorkflowStatus() ([]StepRecord, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	query := `
		SELECT workflow_id, step_key, status, output, error, created_at, updated_at
		FROM steps
		WHERE workflow_id = ?
		ORDER BY created_at
	`

	rows, err := c.db.Query(query, c.workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []StepRecord
	for rows.Next() {
		var record StepRecord
		if err := rows.Scan(
			&record.WorkflowID,
			&record.StepKey,
			&record.Status,
			&record.Output,
			&record.Error,
			&record.CreatedAt,
			&record.UpdatedAt,
		); err != nil {
			return nil, err
		}
		records = append(records, record)
	}

	return records, rows.Err()
}

// ResetWorkflow deletes all step records for a workflow (useful for testing)
func (c *Context) ResetWorkflow() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	_, err := c.db.Exec("DELETE FROM steps WHERE workflow_id = ?", c.workflowID)
	return err
}
