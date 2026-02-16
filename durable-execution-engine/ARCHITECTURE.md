# Architecture Diagrams

## System Architecture

```mermaid
graph TB
    subgraph "Application Layer"
        A[Workflow Code] -->|Uses| B[Durable Context]
    end
    
    subgraph "Engine Layer"
        B --> C[Step Primitive]
        C --> D[Sequence Manager]
        C --> E[Memoization Layer]
        B --> F[Parallel Executor]
    end
    
    subgraph "Storage Layer"
        E --> G[(SQLite DB)]
        D --> G
        F --> G
    end
    
    G --> H[steps table]
    H -->|Stores| I[workflow_id<br/>step_key<br/>status<br/>output]
    
    style A fill:#e1f5ff
    style B fill:#bbdefb
    style C fill:#90caf9
    style G fill:#ffecb3
    style H fill:#ffe082
```

## Execution Flow

```mermaid
sequenceDiagram
    participant W as Workflow
    participant C as Context
    participant S as Step Function
    participant DB as SQLite Database
    
    W->>C: Step(id, fn)
    C->>C: Generate step_key = id_seq
    C->>DB: SELECT * WHERE step_key
    
    alt Step Already Completed
        DB-->>C: Return cached output
        C-->>W: Return memoized result
    else Step Not Found or Failed
        C->>DB: INSERT status=RUNNING
        C->>S: Execute fn()
        alt Execution Success
            S-->>C: Return result
            C->>DB: UPDATE status=COMPLETED, output
            C-->>W: Return result
        else Execution Failed
            S-->>C: Return error
            C->>DB: UPDATE status=FAILED, error
            C-->>W: Return error
        end
    end
```

## Crash and Resume

```mermaid
stateDiagram-v2
    [*] --> Run1: Start Workflow
    Run1 --> Step1: Execute
    Step1 --> Step2: Complete
    Step2 --> Step3: Complete
    Step3 --> Crash: System Crash ⚠️
    
    Crash --> Run2: Resume Workflow
    Run2 --> CheckStep1: Check DB
    CheckStep1 --> SkipStep1: Status=COMPLETED
    SkipStep1 --> CheckStep2: Next
    CheckStep2 --> SkipStep2: Status=COMPLETED
    SkipStep2 --> CheckStep3: Next
    CheckStep3 --> RetryStep3: Status=RUNNING
    RetryStep3 --> Step4: Complete
    Step4 --> [*]: Workflow Complete
    
    note right of SkipStep1
        Memoization in action
        Returns cached result
    end note
    
    note right of RetryStep3
        Retry logic
        Re-executes step
    end note
```

## Sequence Tracking in Loops

```mermaid
graph LR
    subgraph "Loop: for i = 0 to 2"
        A[Step 'process', i=0] -->|seq=1| A1[Key: process_1]
        B[Step 'process', i=1] -->|seq=2| B1[Key: process_2]
        C[Step 'process', i=2] -->|seq=3| C1[Key: process_3]
    end
    
    A1 --> D[(Database)]
    B1 --> D
    C1 --> D
    
    D --> E[Unique Records]
    
    style A fill:#c8e6c9
    style B fill:#c8e6c9
    style C fill:#c8e6c9
    style D fill:#fff9c4
    
    note1[Same step ID<br/>Different sequences]
    note1 -.-> A
    note1 -.-> B
    note1 -.-> C
```

## Parallel Execution

```mermaid
graph TB
    A[Durable Context] -->|Parallel| B[errgroup]
    
    B -->|goroutine 1| C[Step: provision-laptop]
    B -->|goroutine 2| D[Step: provision-access]
    B -->|goroutine 3| E[Step: setup-email]
    
    C -->|mutex lock| F[(SQLite DB)]
    D -->|mutex lock| F
    E -->|mutex lock| F
    
    F --> G[WAL Mode<br/>Concurrent Reads]
    
    C -.->|if any fails| H[errgroup.Wait]
    D -.->|if any fails| H
    E -.->|if any fails| H
    
    H -->|all succeed| I[Continue Workflow]
    H -->|any fails| J[Stop & Return Error]
    
    style A fill:#e1bee7
    style B fill:#ce93d8
    style F fill:#ffe082
    style G fill:#ffd54f
```

## Thread Safety Architecture

```mermaid
graph TB
    subgraph "Concurrent Goroutines"
        G1[Goroutine 1]
        G2[Goroutine 2]
        G3[Goroutine 3]
    end
    
    G1 -->|Step Call| M[Mutex Lock]
    G2 -->|Step Call| M
    G3 -->|Step Call| M
    
    M --> DB[(SQLite DB<br/>WAL Mode)]
    
    DB --> W[Write-Ahead Log]
    W --> C[Checkpoint]
    
    subgraph "Safety Mechanisms"
        M
        DB
        W
        T[Busy Timeout: 5s]
    end
    
    style M fill:#ffcdd2
    style DB fill:#fff9c4
    style W fill:#c8e6c9
    style T fill:#b3e5fc
    
    note1[Only one write<br/>at a time]
    note1 -.-> M
    
    note2[Multiple reads OK<br/>during write]
    note2 -.-> W
```

## Database Schema

```mermaid
erDiagram
    STEPS {
        integer id PK
        text workflow_id
        text step_key UK
        text status
        text output
        text error
        timestamp created_at
        timestamp updated_at
    }
    
    STEPS ||--|| WORKFLOW_ID : "belongs to"
    STEPS ||--|| STEP_KEY : "unique per workflow"
    
    note1[Status Values]
    note1 ||--|| STEPS : "PENDING | RUNNING | COMPLETED | FAILED"
```

## Step Lifecycle

```mermaid
stateDiagram-v2
    [*] --> Checking: Step() called
    Checking --> Memoized: Found & COMPLETED
    Checking --> Retrying: Found & FAILED
    Checking --> Executing: Not Found
    
    Memoized --> [*]: Return cached result
    
    Retrying --> MarkRunning: Update DB
    Executing --> MarkRunning: Insert DB
    
    MarkRunning --> Running: Execute function
    
    Running --> Success: fn() returns result
    Running --> Failed: fn() returns error
    
    Success --> MarkCompleted: Update DB
    Failed --> MarkFailed: Update DB
    
    MarkCompleted --> [*]: Return result
    MarkFailed --> [*]: Return error
```

## Comparison: Normal vs Durable Execution

```mermaid
graph LR
    subgraph "Normal Execution"
        N1[Start] --> N2[Step 1]
        N2 --> N3[Step 2]
        N3 --> N4[Crash ⚠️]
        N4 --> N5[Restart]
        N5 --> N6[Step 1 Again]
        N6 --> N7[Step 2 Again]
    end
    
    subgraph "Durable Execution"
        D1[Start] --> D2[Step 1]
        D2 --> D3[Step 2]
        D3 --> D4[Crash ⚠️]
        D4 --> D5[Restart]
        D5 --> D6[Skip Step 1 ✓]
        D6 --> D7[Skip Step 2 ✓]
        D7 --> D8[Resume Step 3]
    end
    
    style N4 fill:#ffcdd2
    style D4 fill:#ffcdd2
    style D6 fill:#c8e6c9
    style D7 fill:#c8e6c9
```

These diagrams illustrate:
1. Overall system architecture with layers
2. Step execution flow with database interaction
3. Crash recovery and resumption logic
4. How sequence tracking works in loops
5. Parallel execution with thread safety
6. Database schema and relationships
7. Complete step lifecycle
8. Advantages over normal execution
