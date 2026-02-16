# Quick Start Guide

## Prerequisites

- Go 1.21 or later
- SQLite3 (included via go-sqlite3 driver)

## Installation

```bash
# Clone or extract the project
cd durable-execution-engine

# Download dependencies
go mod download

# Run tests
go test ./engine -v

# Build the application
go build -o durable-engine main.go
```

## Running the Demo

### Option 1: Using the build script

```bash
./build.sh
./durable-engine
```

### Option 2: Using go run

```bash
go run main.go
```

## Demo Walkthrough

### 1. Employee Onboarding Workflow

This demonstrates the core durable execution features:

```bash
./durable-engine
> Select option: 1
> Enter name: John Doe
> Enter email: john@company.com
> Enter role: Software Engineer
```

**What happens:**
- Step 1: Creates employee record (sequential)
- Step 2 & 3: Provisions laptop and access (parallel)
- Step 4: Sends welcome email (sequential)

**Try this:**
1. Let it run completely - you'll see all 4 steps execute
2. Run again with the same name - all steps will be skipped (memoized)
3. Run once more and press `Ctrl+C` during step 2 or 3
4. Run again - steps 1 will be skipped, crashed step will resume

### 2. Simulating a Crash

**The Key Feature!**

```bash
./durable-engine
> Select option: 1
▶ Executing step: create-employee-record
✓ Completed step: create-employee-record
▶ Executing step: provision-laptop
^C  # <-- Press Ctrl+C here to crash!

# Now run again
./durable-engine
> Select option: 1
✓ Skipping completed step: create-employee-record  # <-- Memoized!
▶ Executing step: provision-laptop                 # <-- Resumes here!
✓ Completed step: provision-laptop
...
```

### 3. Batch Onboarding (Loop Example)

Demonstrates sequence tracking in loops:

```bash
./durable-engine
> Select option: 2
```

Each employee in the loop gets a unique sequence number, so crashes mid-loop will resume at the exact iteration.

### 4. Conditional Onboarding

Shows how conditionals work with durability:

```bash
./durable-engine
> Select option: 3
> Enter name: Jane Manager
> Is manager? y
```

Manager-specific steps are tracked separately, and on resume, the workflow follows the same conditional path.

## Understanding the Output

```
▶ Executing step: create-employee-record (key: create-employee-record_1)
```
- `▶` = Executing now
- `✓` = Completed (or skipped because already done)
- `⟳` = Retrying a previously failed step
- `key` = Unique identifier (id + sequence number)

## Inspecting the Database

```bash
# View all steps
sqlite3 workflow.db "SELECT workflow_id, step_key, status FROM steps;"

# View completed steps
sqlite3 workflow.db "SELECT step_key, output FROM steps WHERE status = 'COMPLETED';"

# View failed steps
sqlite3 workflow.db "SELECT step_key, error FROM steps WHERE status = 'FAILED';"

# Count steps per workflow
sqlite3 workflow.db "SELECT workflow_id, COUNT(*) FROM steps GROUP BY workflow_id;"
```

## Resetting the Database

```bash
# Via CLI
./durable-engine
> Select option: 5

# Via command line
./durable-engine reset

# Or manually
rm workflow.db
```

## Running Tests

```bash
# All tests
go test ./engine -v

# Specific test
go test ./engine -v -run TestStepMemoization

# With race detector
go test ./engine -v -race

# With coverage
go test ./engine -v -cover
go test ./engine -coverprofile=coverage.out
go tool cover -html=coverage.out
```

## Common Scenarios

### Scenario 1: Complete Success
```
Run 1: All steps execute successfully
Run 2: All steps skipped (memoized)
```

### Scenario 2: Mid-Execution Crash
```
Run 1: Steps 1-2 complete, crash at step 3
Run 2: Steps 1-2 skipped, step 3+ execute
```

### Scenario 3: Step Failure
```
Run 1: Step 2 fails with error
Run 2: Step 1 skipped, step 2 retries and succeeds
```

### Scenario 4: Loop with Crash
```
Run 1: Process items 1-3, crash at item 4
Run 2: Items 1-3 skipped, resumes at item 4
```

## Troubleshooting

### Database locked error
```
Error: database is locked
```
**Solution:** Close any other connections to workflow.db

### Steps not being memoized
```
Issue: Same steps execute multiple times
```
**Solution:** Ensure you're using the same workflow_id

### Parallel steps hanging
```
Issue: Parallel execution doesn't complete
```
**Solution:** Check that all goroutines in Parallel() return properly

## Advanced Usage

### Custom Workflow

```go
package main

import (
    "context"
    "github.com/durable-execution-engine/engine"
)

func MyWorkflow(ctx context.Context) error {
    durableCtx, _ := engine.NewContext(ctx, "my-workflow", "workflow.db")
    defer durableCtx.Close()
    
    // Your steps here
    result, err := engine.Step(durableCtx, "step-1", func() (string, error) {
        // Your logic
        return "done", nil
    })
    
    return nil
}
```

### Error Handling

```go
// Steps that might fail
result, err := engine.Step(durableCtx, "risky-step", func() (Data, error) {
    data, err := apiCall()
    if err != nil {
        return Data{}, fmt.Errorf("API call failed: %w", err)
    }
    return data, nil
})

if err != nil {
    // Step failed - workflow stops
    // Next run will retry this step
    return fmt.Errorf("workflow failed: %w", err)
}
```

### Parallel with Error Handling

```go
err := durableCtx.Parallel(
    func() error {
        _, err := engine.Step(durableCtx, "task-1", func() (T, error) {
            return doTask1()
        })
        return err // Return error to stop all parallel tasks
    },
    func() error {
        _, err := engine.Step(durableCtx, "task-2", func() (T, error) {
            return doTask2()
        })
        return err
    },
)

if err != nil {
    // One of the parallel tasks failed
    // Next run will retry failed tasks, skip completed ones
}
```

## Next Steps

1. Read the full [README.md](README.md) for architecture details
2. Study the [engine/engine.go](engine/engine.go) implementation
3. Explore [examples/onboarding/onboarding.go](examples/onboarding/onboarding.go)
4. Run the test suite: `go test ./engine -v`
5. Build your own durable workflows!

## Support

For issues or questions:
1. Check the README.md for detailed documentation
2. Review the test suite for usage examples
3. Inspect the database to understand state
4. Read the code - it's well-commented!

Happy durable execution! 🚀
