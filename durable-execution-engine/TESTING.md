# Testing Guide

This document describes the comprehensive test suite for the Durable Execution Engine.

## Running Tests

### All Tests
```bash
go test ./engine -v
```

### Specific Test
```bash
go test ./engine -v -run TestStepMemoization
```

### With Race Detection
```bash
go test ./engine -v -race
```

### With Coverage
```bash
go test ./engine -v -cover
go test ./engine -coverprofile=coverage.out
go tool cover -html=coverage.out
```

### Benchmarks (if added)
```bash
go test ./engine -bench=. -benchmem
```

## Test Suite Overview

### 1. TestStepMemoization
**Purpose:** Verify that executed steps are cached and not re-executed

**Test Flow:**
1. Execute a step for the first time
2. Close and reopen the context
3. Execute the same step again
4. Assert that the step function was only called once

**What it proves:**
- ✅ Memoization works correctly
- ✅ Database persistence across sessions
- ✅ Result serialization/deserialization

### 2. TestStepFailureAndRetry
**Purpose:** Verify that failed steps can be retried

**Test Flow:**
1. Execute a step that fails
2. Verify the error is returned
3. Close and reopen context
4. Execute the same step (this time succeeds)
5. Verify success

**What it proves:**
- ✅ Failed steps are marked correctly
- ✅ Failed steps can be retried
- ✅ Retry doesn't affect other steps

### 3. TestSequenceTracking
**Purpose:** Verify sequence numbers work correctly in loops

**Test Flow:**
1. Execute the same step ID 3 times (simulating a loop)
2. Verify each produces different results
3. Verify sequence counter incremented correctly

**What it proves:**
- ✅ Same step ID in loop gets unique keys
- ✅ Sequence counter increments properly
- ✅ Each iteration is tracked separately

### 4. TestParallelExecution
**Purpose:** Verify concurrent step execution works correctly

**Test Flow:**
1. Execute two steps in parallel using Parallel()
2. Verify both complete successfully
3. Verify both results are correct

**What it proves:**
- ✅ Parallel execution works
- ✅ errgroup coordination works
- ✅ Results from parallel steps are accessible

### 5. TestParallelFailure
**Purpose:** Verify parallel execution stops on first failure

**Test Flow:**
1. Execute two parallel steps, one succeeds, one fails
2. Verify the overall Parallel() returns error
3. Verify proper error propagation

**What it proves:**
- ✅ Parallel stops on first error
- ✅ errgroup error handling works
- ✅ Failed parallel steps can be retried

### 6. TestConcurrentWrites
**Purpose:** Verify thread safety with many concurrent writes

**Test Flow:**
1. Start 10 goroutines, each executing a unique step
2. Wait for all to complete
3. Verify no errors occurred

**What it proves:**
- ✅ Mutex protection works
- ✅ No race conditions
- ✅ SQLite handles concurrent writes with WAL

### 7. TestWorkflowResumption
**Purpose:** Verify complete workflow resumption after crash

**Test Flow:**
1. Execute steps 1 and 2
2. Close context (simulating crash)
3. Open new context
4. Execute steps 1, 2, and 3
5. Verify steps 1 and 2 were skipped
6. Verify step 3 executed

**What it proves:**
- ✅ Complete crash recovery works
- ✅ Multiple steps can be memoized
- ✅ Workflow state persists across sessions

### 8. TestAutoStepGeneration
**Purpose:** Verify automatic step ID generation

**Test Flow:**
1. Call AutoStep() without providing an ID
2. Verify it executes successfully
3. Call again and verify memoization

**What it proves:**
- ✅ Automatic ID generation from call stack works
- ✅ AutoStep() has same memoization behavior
- ✅ Bonus feature is functional

### 9. TestTypeSafety
**Purpose:** Verify generic type safety

**Test Flow:**
1. Execute steps with different types (int, string, struct)
2. Verify correct types are returned
3. Verify no type casting needed

**What it proves:**
- ✅ Generics work correctly
- ✅ Type safety is maintained
- ✅ Any type can be used as step result

### 10. TestGetWorkflowStatus
**Purpose:** Verify workflow status inspection

**Test Flow:**
1. Execute multiple steps
2. Call GetWorkflowStatus()
3. Verify correct number of records returned
4. Verify status fields are correct

**What it proves:**
- ✅ Status inspection works
- ✅ All step records are retrievable
- ✅ Status information is accurate

## Test Coverage Goals

| Component | Target Coverage |
|-----------|----------------|
| engine.go | > 90% |
| Step() function | 100% |
| Parallel() function | 100% |
| Database operations | > 95% |

## Manual Testing Scenarios

### Scenario 1: Basic Crash Recovery
```bash
# Terminal 1
go run main.go
> 1 (Employee Onboarding)
> Enter name: Test User
# Wait for "provision-laptop" to show
# Press Ctrl+C

# Terminal 1 again
go run main.go
> 1 (Employee Onboarding)
> Enter name: Test User
# Observe: create-employee-record is skipped
# Observe: provision-laptop resumes
```

### Scenario 2: Parallel Crash
```bash
go run main.go
> 1 (Employee Onboarding)
# Press Ctrl+C during parallel execution
# Run again and observe both parallel steps resume
```

### Scenario 3: Loop Crash
```bash
go run main.go
> 2 (Batch Onboarding)
# Press Ctrl+C after employee #2
# Run again and observe it starts from employee #3
```

### Scenario 4: Failure and Retry
```bash
# Modify onboarding.go to inject a failure:
// In provision-laptop step, add:
if time.Now().Second()%2 == 0 {
    return LaptopProvision{}, fmt.Errorf("simulated failure")
}

# Run workflow - might fail
# Run again - will retry and (likely) succeed
```

## Performance Testing

### Test: Step Execution Overhead
```go
func BenchmarkStepExecution(b *testing.B) {
    ctx := context.Background()
    durableCtx, _ := NewContext(ctx, "bench-workflow", ":memory:")
    defer durableCtx.Close()
    
    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        Step(durableCtx, fmt.Sprintf("step-%d", i), func() (int, error) {
            return i, nil
        })
    }
}
```

### Test: Parallel Throughput
```go
func BenchmarkParallelExecution(b *testing.B) {
    ctx := context.Background()
    durableCtx, _ := NewContext(ctx, "bench-parallel", ":memory:")
    defer durableCtx.Close()
    
    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        durableCtx.Parallel(
            func() error {
                _, err := Step(durableCtx, "task-1", func() (int, error) {
                    return 1, nil
                })
                return err
            },
            func() error {
                _, err := Step(durableCtx, "task-2", func() (int, error) {
                    return 2, nil
                })
                return err
            },
        )
    }
}
```

## Integration Testing

### Test: Complete Onboarding Workflow
```bash
go test -v -run TestOnboardingWorkflow
```

Create in `examples/onboarding/onboarding_test.go`:
```go
func TestOnboardingWorkflow(t *testing.T) {
    dbPath := "test_onboarding.db"
    defer os.Remove(dbPath)
    
    ctx := context.Background()
    
    err := OnboardingWorkflow(ctx, dbPath, "Test User", "test@example.com", "Engineer")
    if err != nil {
        t.Fatalf("Onboarding failed: %v", err)
    }
    
    // Run again - should complete instantly (all memoized)
    start := time.Now()
    err = OnboardingWorkflow(ctx, dbPath, "Test User", "test@example.com", "Engineer")
    duration := time.Since(start)
    
    if err != nil {
        t.Fatalf("Second run failed: %v", err)
    }
    
    if duration > 1*time.Second {
        t.Errorf("Memoized workflow took too long: %v", duration)
    }
}
```

## Stress Testing

### Test: Many Concurrent Workflows
```go
func TestManyConcurrentWorkflows(t *testing.T) {
    dbPath := "test_concurrent_workflows.db"
    defer os.Remove(dbPath)
    
    ctx := context.Background()
    numWorkflows := 100
    
    var wg sync.WaitGroup
    errors := make(chan error, numWorkflows)
    
    for i := 0; i < numWorkflows; i++ {
        wg.Add(1)
        go func(id int) {
            defer wg.Done()
            
            workflowID := fmt.Sprintf("workflow-%d", id)
            durableCtx, err := NewContext(ctx, workflowID, dbPath)
            if err != nil {
                errors <- err
                return
            }
            defer durableCtx.Close()
            
            _, err = Step(durableCtx, "step", func() (int, error) {
                time.Sleep(10 * time.Millisecond)
                return id, nil
            })
            
            if err != nil {
                errors <- err
            }
        }(i)
    }
    
    wg.Wait()
    close(errors)
    
    for err := range errors {
        t.Errorf("Workflow failed: %v", err)
    }
}
```

## Edge Cases to Test

1. **Empty Step Function**
```go
_, err := Step(ctx, "empty", func() (interface{}, error) {
    return nil, nil
})
```

2. **Large Result Serialization**
```go
type LargeData struct {
    Data []byte
}

large := LargeData{Data: make([]byte, 1024*1024)} // 1MB
_, err := Step(ctx, "large", func() (LargeData, error) {
    return large, nil
})
```

3. **Nested Parallel Calls**
```go
err := ctx.Parallel(
    func() error {
        return ctx.Parallel(
            func() error { return Step(...) },
            func() error { return Step(...) },
        )
    },
)
```

4. **Context Cancellation**
```go
ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
defer cancel()

durableCtx, _ := NewContext(ctx, "timeout-workflow", dbPath)
// Test behavior when context is cancelled
```

## Continuous Integration

### GitHub Actions Example
```yaml
name: Tests
on: [push, pull_request]
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v2
      - uses: actions/setup-go@v2
        with:
          go-version: 1.21
      - run: go test ./engine -v -race -cover
```

## Test Data Cleanup

Always clean up test databases:
```go
func TestSomething(t *testing.T) {
    dbPath := "test_specific.db"
    defer os.Remove(dbPath)
    
    // Test code here
}
```

## Debugging Failed Tests

### Enable SQLite Query Logging
Add to engine.go temporarily:
```go
db, err := sql.Open("sqlite3", dbPath+"?_trace=1")
```

### View Database State
```bash
sqlite3 test_xyz.db ".dump"
sqlite3 test_xyz.db "SELECT * FROM steps;"
```

### Race Detector Output
```bash
go test ./engine -v -race 2>&1 | grep -A 10 "WARNING: DATA RACE"
```

## Expected Test Results

When all tests pass, you should see:
```
=== RUN   TestStepMemoization
--- PASS: TestStepMemoization (0.01s)
=== RUN   TestStepFailureAndRetry
--- PASS: TestStepFailureAndRetry (0.01s)
=== RUN   TestSequenceTracking
--- PASS: TestSequenceTracking (0.01s)
=== RUN   TestParallelExecution
--- PASS: TestParallelExecution (0.10s)
=== RUN   TestParallelFailure
--- PASS: TestParallelFailure (0.10s)
=== RUN   TestConcurrentWrites
--- PASS: TestConcurrentWrites (0.02s)
=== RUN   TestWorkflowResumption
--- PASS: TestWorkflowResumption (0.01s)
=== RUN   TestAutoStepGeneration
--- PASS: TestAutoStepGeneration (0.01s)
=== RUN   TestTypeSafety
--- PASS: TestTypeSafety (0.01s)
=== RUN   TestGetWorkflowStatus
--- PASS: TestGetWorkflowStatus (0.01s)
PASS
ok      github.com/durable-execution-engine/engine     0.295s
```

## Contributing Tests

When adding new features, add corresponding tests:
1. Unit tests for the feature
2. Integration test showing it works in a workflow
3. Edge cases
4. Documentation in this file

Keep test coverage above 90%!
