# Durable Execution Engine

A native durable execution engine implemented in Go that allows developers to write workflows using standard control flow (loops, conditionals, concurrency) that can survive crashes and resume from the exact point of failure.

## 🎯 Features

- **✅ Durable Execution**: Workflows survive crashes and resume without re-executing completed steps
- **🔄 Automatic Memoization**: Results are cached in SQLite, steps return cached values on resume
- **🔢 Sequence Tracking**: Logical clock ensures steps in loops/conditionals are uniquely identified
- **⚡ Parallel Execution**: Thread-safe concurrent step execution using errgroups
- **🎨 Type Safety**: Generic-based API supports any return type
- **🔍 Auto Step IDs**: Bonus feature - automatically generate step IDs from call stack
- **🛡️ Resilience**: Handles failures, retries, and the "zombie step" problem

## 🏗️ Architecture

### Core Components

1. **Durable Context**: Manages workflow state, database connection, and sequence tracking
2. **Step Primitive**: Generic function wrapper that provides durability guarantees
3. **Persistence Layer**: SQLite database storing step execution history
4. **Sequence Management**: Atomic counter combining step ID + sequence number for uniqueness

### How It Works

```
┌─────────────────────────────────────────────────────────────┐
│                     Workflow Execution                       │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  1. Check if step exists in DB with (workflow_id, step_key) │
│     ↓                                                        │
│  2. If COMPLETED → Return cached result (skip execution)    │
│     ↓                                                        │
│  3. If not exists or FAILED → Mark as RUNNING               │
│     ↓                                                        │
│  4. Execute step function                                   │
│     ↓                                                        │
│  5. Serialize result to JSON                                │
│     ↓                                                        │
│  6. Mark as COMPLETED with result (or FAILED with error)    │
│     ↓                                                        │
│  7. Return result                                           │
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

### Sequence Tracking

The engine uses a **logical clock** (atomic counter) to ensure unique step identification:

```
Step ID: "create-user"
Sequence: 1, 2, 3, ...
Step Key: "create-user_1", "create-user_2", "create-user_3"
```

This allows the same step ID to be used in loops while maintaining uniqueness:

```go
for i := 0; i < 5; i++ {
    // Each iteration gets a unique step_key automatically
    result, err := engine.Step(ctx, "process-item", func() (string, error) {
        return processItem(i)
    })
}
```

**Why this works:**
- The sequence counter increments on every `Step()` call
- Even with the same `id`, each call gets a unique `step_key` = `id_sequence`
- On resume, the workflow follows the same execution path, so sequence numbers align
- Completed steps are skipped (memoized), failed/missing steps execute

### Thread Safety

The engine ensures thread-safe concurrent writes through:

1. **Mutex Protection**: All database operations are protected by `sync.Mutex`
2. **WAL Mode**: SQLite Write-Ahead Logging for better concurrency
3. **Busy Timeout**: 5-second timeout handles `SQLITE_BUSY` errors
4. **Errgroup Integration**: Parallel steps use `golang.org/x/sync/errgroup` for coordination

```go
// Thread-safe parallel execution
err := durableCtx.Parallel(
    func() error {
        return Step(ctx, "task-1", func() (T, error) { ... })
    },
    func() error {
        return Step(ctx, "task-2", func() (T, error) { ... })
    },
)
```

### Handling the "Zombie Step" Problem

**Problem**: A crash between step execution and commit results in a "running" step that never completes.

**Our Solution**:
1. Steps marked as `RUNNING` can be retried on workflow resume
2. The idempotency of steps ensures safe re-execution
3. Database transactions ensure atomic status updates
4. WAL mode provides crash recovery at the SQLite level

**Trade-offs**:
- Steps must be idempotent (safe to execute multiple times)
- External side effects should use unique identifiers to detect duplicates
- For critical operations, implement additional safeguards (e.g., distributed locks)

## 📦 Installation

```bash
git clone <repository-url>
cd durable-execution-engine
go mod download
```

## 🚀 Quick Start

### Basic Usage

```go
package main

import (
    "context"
    "github.com/durable-execution-engine/engine"
)

func main() {
    ctx := context.Background()
    
    // Create a durable context
    durableCtx, err := engine.NewContext(ctx, "my-workflow", "workflow.db")
    if err != nil {
        panic(err)
    }
    defer durableCtx.Close()
    
    // Execute durable steps
    user, err := engine.Step(durableCtx, "create-user", func() (User, error) {
        return createUser("john@example.com")
    })
    
    email, err := engine.Step(durableCtx, "send-email", func() (Email, error) {
        return sendWelcomeEmail(user)
    })
}
```

### Parallel Execution

```go
var laptop LaptopProvision
var access AccessProvision

err := durableCtx.Parallel(
    func() error {
        var err error
        laptop, err = engine.Step(durableCtx, "provision-laptop", func() (LaptopProvision, error) {
            return provisionLaptop()
        })
        return err
    },
    func() error {
        var err error
        access, err = engine.Step(durableCtx, "provision-access", func() (AccessProvision, error) {
            return provisionAccess()
        })
        return err
    },
)
```

### Loops and Conditionals

```go
// Loops - each iteration gets unique sequence number
for i, item := range items {
    result, err := engine.Step(durableCtx, "process-item", func() (Result, error) {
        return processItem(item)
    })
}

// Conditionals
if isManager {
    _, err := engine.Step(durableCtx, "manager-setup", func() (bool, error) {
        return setupManagerAccess()
    })
}
```

### Auto Step IDs (Bonus Feature)

```go
// Step ID is automatically generated from call stack
result, err := engine.AutoStep(durableCtx, func() (string, error) {
    return "no manual ID needed!", nil
})
// Generated key example: "/path/to/file.go:42:main.MyFunc_1"
```

## 🎬 Running the Demo

### Interactive CLI

```bash
go run main.go
```

The CLI provides:
1. **Employee Onboarding Workflow** - Full example with sequential and parallel steps
2. **Batch Onboarding** - Demonstrates loop handling
3. **Conditional Onboarding** - Shows conditional logic with durability
4. **View Workflow Status** - Inspect step records
5. **Reset Database** - Clear all workflow history

### Simulating Crashes

Press `Ctrl+C` at any point during execution to simulate a crash. Then run the program again - it will resume from where it left off!

```bash
# First run - crashes during execution
$ go run main.go
> Select option: 1
> Enter name: John Doe
▶ Executing step: create-employee-record
✓ Completed step: create-employee-record
▶ Executing step: provision-laptop
^C  # <-- Simulated crash!

# Second run - resumes automatically
$ go run main.go
> Select option: 1
> Enter name: John Doe
✓ Skipping completed step: create-employee-record
✓ Skipping completed step: provision-laptop
▶ Executing step: provision-access
✓ Completed step: provision-access
✓ Completed step: send-welcome-email
```

### Reset Database

```bash
go run main.go reset
```

## 🧪 Running Tests

```bash
# Run all tests
go test ./engine -v

# Run specific test
go test ./engine -v -run TestStepMemoization

# Run with race detector
go test ./engine -v -race

# Run with coverage
go test ./engine -v -cover
```

### Test Coverage

The test suite covers:
- ✅ Step memoization and caching
- ✅ Failure handling and retry
- ✅ Sequence tracking in loops
- ✅ Parallel execution
- ✅ Concurrent database writes
- ✅ Workflow resumption after crashes
- ✅ Auto step ID generation
- ✅ Type safety with generics
- ✅ Workflow status inspection

## 📁 Project Structure

```
durable-execution-engine/
├── engine/
│   ├── engine.go          # Core durable execution engine
│   └── engine_test.go     # Comprehensive test suite
├── examples/
│   └── onboarding/
│       └── onboarding.go  # Employee onboarding workflow examples
├── main.go                # Interactive CLI application
├── go.mod                 # Go module definition
├── README.md              # This file
└── Prompts.txt           # AI prompts used during development
```

## 🔍 Database Schema

```sql
CREATE TABLE steps (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workflow_id TEXT NOT NULL,
    step_key TEXT NOT NULL,           -- Unique: step_id_sequence
    status TEXT NOT NULL,              -- PENDING, RUNNING, COMPLETED, FAILED
    output TEXT,                       -- JSON serialized result
    error TEXT,                        -- Error message if failed
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(workflow_id, step_key)
);
```

### Inspecting the Database

```bash
sqlite3 workflow.db

# View all steps
SELECT workflow_id, step_key, status FROM steps;

# View completed steps
SELECT step_key, output FROM steps WHERE status = 'COMPLETED';

# View failed steps
SELECT step_key, error FROM steps WHERE status = 'FAILED';
```

## 🎯 Design Decisions

### Why SQLite?

- **Embedded**: No separate database server required
- **ACID**: Full transaction support with crash recovery
- **WAL Mode**: Enables concurrent reads during writes
- **Portable**: Single file database, easy to backup/restore

### Why Atomic Counter for Sequences?

- **Thread-safe**: No race conditions in parallel execution
- **Deterministic**: Same execution path yields same sequence numbers
- **Simple**: No complex state management required
- **Efficient**: Lock-free atomic operations

### Why Generics?

- **Type Safety**: Compile-time type checking for step results
- **Developer Experience**: No type assertions or reflection needed
- **Performance**: No runtime type conversion overhead

### Idempotency Requirements

Steps should be designed to be idempotent:

```go
// ❌ Not idempotent
Step(ctx, "increment-counter", func() (int, error) {
    counter++  // Side effect on replay
    return counter, nil
})

// ✅ Idempotent
Step(ctx, "create-user", func() (User, error) {
    // Use unique email as idempotency key
    user, err := db.CreateOrGet(email)
    return user, err
})
```

## 🚧 Limitations & Future Improvements

### Current Limitations

1. **Local Only**: Single-node execution (no distributed coordination)
2. **No Timeouts**: Steps run indefinitely (no execution time limits)
3. **No Cancellation**: Cannot cancel in-flight steps
4. **No Retries**: Failed steps require manual retry via workflow restart
5. **No Versioning**: Schema changes require manual migration

### Potential Enhancements

- **Distributed Execution**: Add etcd/Consul for distributed locking
- **Timeout Support**: Context-based timeouts for steps
- **Automatic Retries**: Configurable retry policies with exponential backoff
- **Step Cancellation**: Graceful cancellation of running steps
- **Workflow Versioning**: Support schema evolution
- **Observability**: Metrics, tracing, and structured logging
- **Web Dashboard**: UI for monitoring workflow status
- **Sub-workflows**: Compose workflows from other workflows

## 🎓 Learning Resources

This project demonstrates key distributed systems concepts:

- **Idempotency**: Operations that can be safely repeated
- **Deterministic Replay**: Reproducing execution by following the same path
- **Event Sourcing**: Storing state transitions rather than current state
- **Exactly-Once Semantics**: Ensuring side effects happen exactly once
- **Optimistic Concurrency**: Using sequence numbers for conflict detection

## 📚 Inspired By

- [Temporal](https://temporal.io/) - Durable execution for microservices
- [DBOS](https://www.dbos.dev/) - Transactional workflows on databases  
- [Azure Durable Functions](https://learn.microsoft.com/en-us/azure/azure-functions/durable/) - Serverless orchestration
- [Cadence](https://cadenceworkflow.io/) - Fault-tolerant workflow orchestration

## 📝 License

MIT License - feel free to use this in your projects!

## 🤝 Contributing

Contributions welcome! Please feel free to submit issues or pull requests.

---

**Built with ❤️ and Go**
