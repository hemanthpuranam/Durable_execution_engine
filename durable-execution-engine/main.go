package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/durable-execution-engine/examples/onboarding"
)

const dbPath = "workflow.db"

func main() {
	// Setup signal handling for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		fmt.Println("\n\n🛑 Received interrupt signal - simulating crash!")
		fmt.Println("Run the program again to resume from where it left off.")
		os.Exit(1)
	}()

	if len(os.Args) > 1 && os.Args[1] == "reset" {
		fmt.Println("🔄 Resetting workflow database...")
		if err := os.Remove(dbPath); err != nil && !os.IsNotExist(err) {
			fmt.Printf("Error removing database: %v\n", err)
		}
		fmt.Println("✓ Database reset complete")
		return
	}

	printBanner()

	reader := bufio.NewReader(os.Stdin)

	for {
		fmt.Println("\n=== Durable Execution Engine Demo ===")
		fmt.Println("1. Run Employee Onboarding Workflow")
		fmt.Println("2. Run Batch Onboarding (Loop Example)")
		fmt.Println("3. Run Conditional Onboarding (Manager)")
		fmt.Println("4. View Workflow Status")
		fmt.Println("5. Reset Database")
		fmt.Println("6. Exit")
		fmt.Print("\nSelect an option (1-6): ")

		input, _ := reader.ReadString('\n')
		choice := strings.TrimSpace(input)

		switch choice {
		case "1":
			runOnboardingWorkflow(ctx, reader)
		case "2":
			runBatchOnboarding(ctx)
		case "3":
			runConditionalOnboarding(ctx, reader)
		case "4":
			viewWorkflowStatus()
		case "5":
			resetDatabase()
		case "6":
			fmt.Println("Goodbye!")
			return
		default:
			fmt.Println("Invalid choice, please try again")
		}
	}
}

func printBanner() {
	banner := `
╔══════════════════════════════════════════════════════════════╗
║                                                              ║
║         DURABLE EXECUTION ENGINE - DEMO                      ║
║                                                              ║
║  This demo shows how workflows can survive crashes and       ║
║  resume from exactly where they left off.                   ║
║                                                              ║
║  💡 Tip: Press Ctrl+C at any time to simulate a crash!      ║
║                                                              ║
╚══════════════════════════════════════════════════════════════╝
`
	fmt.Println(banner)
}

func runOnboardingWorkflow(ctx context.Context, reader *bufio.Reader) {
	fmt.Println("\n--- Employee Onboarding Workflow ---")
	fmt.Print("Enter employee name (or press Enter for default 'John Doe'): ")
	nameInput, _ := reader.ReadString('\n')
	name := strings.TrimSpace(nameInput)
	if name == "" {
		name = "John Doe"
	}

	fmt.Print("Enter employee email (or press Enter for default 'john.doe@company.com'): ")
	emailInput, _ := reader.ReadString('\n')
	email := strings.TrimSpace(emailInput)
	if email == "" {
		email = "john.doe@company.com"
	}

	fmt.Print("Enter role (or press Enter for default 'Software Engineer'): ")
	roleInput, _ := reader.ReadString('\n')
	role := strings.TrimSpace(roleInput)
	if role == "" {
		role = "Software Engineer"
	}

	fmt.Println("\n⚠️  Press Ctrl+C at any time to simulate a crash!")
	fmt.Println("Then run the program again to see it resume.\n")

	time.Sleep(2 * time.Second)

	if err := onboarding.OnboardingWorkflow(ctx, dbPath, name, email, role); err != nil {
		fmt.Printf("\n❌ Workflow failed: %v\n", err)
		fmt.Println("Run the program again to retry from the failure point.")
	} else {
		fmt.Println("\n✅ Workflow completed successfully!")
	}

	fmt.Print("\nPress Enter to continue...")
	reader.ReadString('\n')
}

func runBatchOnboarding(ctx context.Context) {
	fmt.Println("\n--- Batch Onboarding (Loop Example) ---")
	fmt.Println("This will onboard 5 employees sequentially.")
	fmt.Println("⚠️  Press Ctrl+C during execution to simulate a crash!\n")

	employees := []string{
		"Alice Johnson",
		"Bob Smith",
		"Carol Williams",
		"David Brown",
		"Eve Davis",
	}

	time.Sleep(2 * time.Second)

	if err := onboarding.OnboardingWithLoopExample(ctx, dbPath, employees); err != nil {
		fmt.Printf("\n❌ Batch onboarding failed: %v\n", err)
		fmt.Println("Run the program again to resume from where it left off.")
	} else {
		fmt.Println("\n✅ Batch onboarding completed successfully!")
	}

	fmt.Print("\nPress Enter to continue...")
	bufio.NewReader(os.Stdin).ReadString('\n')
}

func runConditionalOnboarding(ctx context.Context, reader *bufio.Reader) {
	fmt.Println("\n--- Conditional Onboarding (Manager Example) ---")
	fmt.Print("Enter employee name (or press Enter for 'Jane Manager'): ")
	nameInput, _ := reader.ReadString('\n')
	name := strings.TrimSpace(nameInput)
	if name == "" {
		name = "Jane Manager"
	}

	fmt.Print("Is this person a manager? (y/n, or press Enter for 'y'): ")
	isManagerInput, _ := reader.ReadString('\n')
	isManager := strings.ToLower(strings.TrimSpace(isManagerInput)) != "n"

	fmt.Println("\n⚠️  Press Ctrl+C at any time to simulate a crash!\n")
	time.Sleep(2 * time.Second)

	if err := onboarding.OnboardingWithConditionalExample(ctx, dbPath, name, isManager); err != nil {
		fmt.Printf("\n❌ Conditional onboarding failed: %v\n", err)
	} else {
		fmt.Println("\n✅ Conditional onboarding completed successfully!")
	}

	fmt.Print("\nPress Enter to continue...")
	reader.ReadString('\n')
}

func viewWorkflowStatus() {
	fmt.Println("\n--- Workflow Status ---")
	fmt.Println("Note: This would show the status of all steps in the database.")
	fmt.Println("You can inspect the workflow.db file directly to see step records.")
	fmt.Printf("\nDatabase location: %s\n", dbPath)

	// Check if database exists
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		fmt.Println("No workflows have been executed yet.")
	} else {
		fmt.Println("Database exists. Use 'sqlite3 workflow.db' to inspect it.")
		fmt.Println("\nExample query:")
		fmt.Println("  sqlite3 workflow.db 'SELECT workflow_id, step_key, status FROM steps;'")
	}

	fmt.Print("\nPress Enter to continue...")
	bufio.NewReader(os.Stdin).ReadString('\n')
}

func resetDatabase() {
	fmt.Print("\n⚠️  Are you sure you want to reset the database? This will delete all workflow history. (y/n): ")
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')

	if strings.ToLower(strings.TrimSpace(input)) == "y" {
		if err := os.Remove(dbPath); err != nil && !os.IsNotExist(err) {
			fmt.Printf("❌ Error removing database: %v\n", err)
		} else {
			fmt.Println("✅ Database reset successfully!")
		}
	} else {
		fmt.Println("Reset cancelled.")
	}

	fmt.Print("\nPress Enter to continue...")
	reader.ReadString('\n')
}
