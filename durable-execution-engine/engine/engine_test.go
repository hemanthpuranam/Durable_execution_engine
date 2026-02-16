package engine

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

func TestStepMemoization(t *testing.T) {
	dbPath := "test_memoization.db"
	defer os.Remove(dbPath)

	ctx := context.Background()
	workflowID := "test-workflow-1"

	// First execution
	durableCtx, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}

	executionCount := 0
	result, err := Step(durableCtx, "test-step", func() (string, error) {
		executionCount++
		return "hello", nil
	})

	if err != nil {
		t.Fatalf("Step failed: %v", err)
	}

	if result != "hello" {
		t.Errorf("Expected 'hello', got '%s'", result)
	}

	if executionCount != 1 {
		t.Errorf("Expected 1 execution, got %d", executionCount)
	}

	durableCtx.Close()

	// Second execution - should be memoized
	durableCtx2, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}
	defer durableCtx2.Close()

	result2, err := Step(durableCtx2, "test-step", func() (string, error) {
		executionCount++
		return "hello", nil
	})

	if err != nil {
		t.Fatalf("Step failed: %v", err)
	}

	if result2 != "hello" {
		t.Errorf("Expected 'hello', got '%s'", result2)
	}

	if executionCount != 1 {
		t.Errorf("Expected step to be memoized (1 execution), but got %d executions", executionCount)
	}
}

func TestStepFailureAndRetry(t *testing.T) {
	dbPath := "test_failure.db"
	defer os.Remove(dbPath)

	ctx := context.Background()
	workflowID := "test-workflow-failure"

	durableCtx, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}

	// First execution - will fail
	_, err = Step(durableCtx, "failing-step", func() (string, error) {
		return "", fmt.Errorf("simulated failure")
	})

	if err == nil {
		t.Error("Expected error, got nil")
	}

	durableCtx.Close()

	// Second execution - should retry and succeed
	durableCtx2, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}
	defer durableCtx2.Close()

	result, err := Step(durableCtx2, "failing-step", func() (string, error) {
		return "success", nil
	})

	if err != nil {
		t.Errorf("Expected success on retry, got error: %v", err)
	}

	if result != "success" {
		t.Errorf("Expected 'success', got '%s'", result)
	}
}

func TestSequenceTracking(t *testing.T) {
	dbPath := "test_sequence.db"
	defer os.Remove(dbPath)

	ctx := context.Background()
	workflowID := "test-workflow-sequence"

	durableCtx, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}
	defer durableCtx.Close()

	// Execute same step ID multiple times (like in a loop)
	results := []string{}
	for i := 0; i < 3; i++ {
		result, err := Step(durableCtx, "loop-step", func() (string, error) {
			return fmt.Sprintf("iteration-%d", i), nil
		})
		if err != nil {
			t.Fatalf("Step failed at iteration %d: %v", i, err)
		}
		results = append(results, result)
	}

	// Each iteration should have executed and produced different results
	for i, result := range results {
		expected := fmt.Sprintf("iteration-%d", i)
		if result != expected {
			t.Errorf("Iteration %d: expected '%s', got '%s'", i, expected, result)
		}
	}

	// Verify sequence counter incremented
	if durableCtx.sequenceCounter.Load() != 3 {
		t.Errorf("Expected sequence counter to be 3, got %d", durableCtx.sequenceCounter.Load())
	}
}

func TestParallelExecution(t *testing.T) {
	dbPath := "test_parallel.db"
	defer os.Remove(dbPath)

	ctx := context.Background()
	workflowID := "test-workflow-parallel"

	durableCtx, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}
	defer durableCtx.Close()

	var result1, result2 string
	var mu sync.Mutex

	err = durableCtx.Parallel(
		func() error {
			res, err := Step(durableCtx, "parallel-step-1", func() (string, error) {
				time.Sleep(100 * time.Millisecond)
				return "result1", nil
			})
			mu.Lock()
			result1 = res
			mu.Unlock()
			return err
		},
		func() error {
			res, err := Step(durableCtx, "parallel-step-2", func() (string, error) {
				time.Sleep(100 * time.Millisecond)
				return "result2", nil
			})
			mu.Lock()
			result2 = res
			mu.Unlock()
			return err
		},
	)

	if err != nil {
		t.Fatalf("Parallel execution failed: %v", err)
	}

	if result1 != "result1" {
		t.Errorf("Expected result1, got %s", result1)
	}

	if result2 != "result2" {
		t.Errorf("Expected result2, got %s", result2)
	}
}

func TestParallelFailure(t *testing.T) {
	dbPath := "test_parallel_failure.db"
	defer os.Remove(dbPath)

	ctx := context.Background()
	workflowID := "test-workflow-parallel-fail"

	durableCtx, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}
	defer durableCtx.Close()

	err = durableCtx.Parallel(
		func() error {
			_, err := Step(durableCtx, "parallel-success", func() (string, error) {
				time.Sleep(50 * time.Millisecond)
				return "success", nil
			})
			return err
		},
		func() error {
			_, err := Step(durableCtx, "parallel-failure", func() (string, error) {
				time.Sleep(100 * time.Millisecond)
				return "", fmt.Errorf("parallel failure")
			})
			return err
		},
	)

	if err == nil {
		t.Error("Expected parallel execution to fail, but it succeeded")
	}
}

func TestConcurrentWrites(t *testing.T) {
	dbPath := "test_concurrent.db"
	defer os.Remove(dbPath)

	ctx := context.Background()
	workflowID := "test-workflow-concurrent"

	durableCtx, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}
	defer durableCtx.Close()

	// Simulate many concurrent writes
	concurrency := 10
	var wg sync.WaitGroup
	errors := make(chan error, concurrency)

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, err := Step(durableCtx, fmt.Sprintf("concurrent-step-%d", index), func() (int, error) {
				return index, nil
			})
			if err != nil {
				errors <- err
			}
		}(i)
	}

	wg.Wait()
	close(errors)

	for err := range errors {
		t.Errorf("Concurrent write failed: %v", err)
	}
}

func TestWorkflowResumption(t *testing.T) {
	dbPath := "test_resumption.db"
	defer os.Remove(dbPath)

	ctx := context.Background()
	workflowID := "test-workflow-resumption"

	// First execution - complete first two steps
	durableCtx, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}

	step1Executed := false
	_, err = Step(durableCtx, "step-1", func() (string, error) {
		step1Executed = true
		return "step1-done", nil
	})
	if err != nil {
		t.Fatalf("Step 1 failed: %v", err)
	}

	step2Executed := false
	_, err = Step(durableCtx, "step-2", func() (string, error) {
		step2Executed = true
		return "step2-done", nil
	})
	if err != nil {
		t.Fatalf("Step 2 failed: %v", err)
	}

	durableCtx.Close()

	// Second execution - resume and complete step 3
	durableCtx2, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}
	defer durableCtx2.Close()

	// Reset execution flags
	step1Executed = false
	step2Executed = false
	step3Executed := false

	// Steps 1 and 2 should be skipped (memoized)
	_, err = Step(durableCtx2, "step-1", func() (string, error) {
		step1Executed = true
		return "step1-done", nil
	})
	if err != nil {
		t.Fatalf("Step 1 failed on resume: %v", err)
	}

	_, err = Step(durableCtx2, "step-2", func() (string, error) {
		step2Executed = true
		return "step2-done", nil
	})
	if err != nil {
		t.Fatalf("Step 2 failed on resume: %v", err)
	}

	// Step 3 should execute
	_, err = Step(durableCtx2, "step-3", func() (string, error) {
		step3Executed = true
		return "step3-done", nil
	})
	if err != nil {
		t.Fatalf("Step 3 failed: %v", err)
	}

	// Verify execution pattern
	if step1Executed {
		t.Error("Step 1 should not have executed (should be memoized)")
	}
	if step2Executed {
		t.Error("Step 2 should not have executed (should be memoized)")
	}
	if !step3Executed {
		t.Error("Step 3 should have executed")
	}
}

func TestAutoStepGeneration(t *testing.T) {
	dbPath := "test_autostep.db"
	defer os.Remove(dbPath)

	ctx := context.Background()
	workflowID := "test-workflow-autostep"

	durableCtx, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}
	defer durableCtx.Close()

	// Execute AutoStep
	result, err := AutoStep(durableCtx, func() (string, error) {
		return "auto-generated", nil
	})

	if err != nil {
		t.Fatalf("AutoStep failed: %v", err)
	}

	if result != "auto-generated" {
		t.Errorf("Expected 'auto-generated', got '%s'", result)
	}

	// Second execution should be memoized
	executionCount := 0
	result2, err := AutoStep(durableCtx, func() (string, error) {
		executionCount++
		return "auto-generated", nil
	})

	if err != nil {
		t.Fatalf("AutoStep failed on second call: %v", err)
	}

	if result2 != "auto-generated" {
		t.Errorf("Expected 'auto-generated', got '%s'", result2)
	}

	if executionCount != 0 {
		t.Error("AutoStep should have been memoized on second call")
	}
}

func TestTypeSafety(t *testing.T) {
	dbPath := "test_typesafety.db"
	defer os.Remove(dbPath)

	ctx := context.Background()
	workflowID := "test-workflow-types"

	durableCtx, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}
	defer durableCtx.Close()

	// Test different types
	intResult, err := Step(durableCtx, "int-step", func() (int, error) {
		return 42, nil
	})
	if err != nil || intResult != 42 {
		t.Errorf("Int step failed: %v, result: %d", err, intResult)
	}

	stringResult, err := Step(durableCtx, "string-step", func() (string, error) {
		return "hello", nil
	})
	if err != nil || stringResult != "hello" {
		t.Errorf("String step failed: %v, result: %s", err, stringResult)
	}

	type CustomStruct struct {
		Name  string
		Value int
	}

	structResult, err := Step(durableCtx, "struct-step", func() (CustomStruct, error) {
		return CustomStruct{Name: "test", Value: 123}, nil
	})
	if err != nil || structResult.Name != "test" || structResult.Value != 123 {
		t.Errorf("Struct step failed: %v, result: %+v", err, structResult)
	}
}

func TestGetWorkflowStatus(t *testing.T) {
	dbPath := "test_status.db"
	defer os.Remove(dbPath)

	ctx := context.Background()
	workflowID := "test-workflow-status"

	durableCtx, err := NewContext(ctx, workflowID, dbPath)
	if err != nil {
		t.Fatalf("Failed to create context: %v", err)
	}
	defer durableCtx.Close()

	// Execute some steps
	Step(durableCtx, "step-1", func() (string, error) { return "done", nil })
	Step(durableCtx, "step-2", func() (string, error) { return "done", nil })

	// Get status
	status, err := durableCtx.GetWorkflowStatus()
	if err != nil {
		t.Fatalf("Failed to get workflow status: %v", err)
	}

	if len(status) != 2 {
		t.Errorf("Expected 2 steps, got %d", len(status))
	}

	for _, record := range status {
		if record.Status != StatusCompleted {
			t.Errorf("Expected status COMPLETED, got %s", record.Status)
		}
	}
}
