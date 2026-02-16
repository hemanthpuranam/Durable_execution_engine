package onboarding

import (
	"context"
	"fmt"
	"time"

	"github.com/durable-execution-engine/engine"
)

// Employee represents an employee record
type Employee struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	StartDate time.Time `json:"start_date"`
}

// LaptopProvision represents a laptop provisioning result
type LaptopProvision struct {
	LaptopID string `json:"laptop_id"`
	Model    string `json:"model"`
	SerialNo string `json:"serial_no"`
}

// AccessProvision represents access provisioning result
type AccessProvision struct {
	Systems  []string `json:"systems"`
	VPNSetup bool     `json:"vpn_setup"`
	BadgeID  string   `json:"badge_id"`
}

// WelcomeEmail represents a welcome email result
type WelcomeEmail struct {
	Sent      bool   `json:"sent"`
	MessageID string `json:"message_id"`
}

// OnboardingWorkflow executes the complete employee onboarding process
func OnboardingWorkflow(ctx context.Context, dbPath string, employeeName, employeeEmail, role string) error {
	// Create a durable execution context
	workflowID := fmt.Sprintf("onboarding-%s-%d", employeeName, time.Now().Unix())
	durableCtx, err := engine.NewContext(ctx, workflowID, dbPath)
	if err != nil {
		return fmt.Errorf("failed to create durable context: %w", err)
	}
	defer durableCtx.Close()

	fmt.Println("\n=== Starting Employee Onboarding Workflow ===")
	fmt.Printf("Workflow ID: %s\n", workflowID)
	fmt.Printf("Employee: %s (%s)\n", employeeName, employeeEmail)
	fmt.Printf("Role: %s\n\n", role)

	// Step 1: Create Employee Record (Sequential)
	employee, err := engine.Step(durableCtx, "create-employee-record", func() (Employee, error) {
		fmt.Println("Creating employee record in HR system...")
		time.Sleep(1 * time.Second) // Simulate API call

		emp := Employee{
			ID:        fmt.Sprintf("EMP-%d", time.Now().Unix()),
			Name:      employeeName,
			Email:     employeeEmail,
			Role:      role,
			StartDate: time.Now(),
		}

		fmt.Printf("  → Employee created with ID: %s\n", emp.ID)
		return emp, nil
	})

	if err != nil {
		return fmt.Errorf("failed to create employee record: %w", err)
	}

	// Steps 2 & 3: Provision Laptop and Access (Parallel)
	fmt.Println("\n--- Running Parallel Provisioning ---")

	var laptop LaptopProvision
	var access AccessProvision

	err = durableCtx.Parallel(
		// Provision Laptop
		func() error {
			var err error
			laptop, err = engine.Step(durableCtx, "provision-laptop", func() (LaptopProvision, error) {
				fmt.Println("Provisioning laptop...")
				time.Sleep(2 * time.Second) // Simulate IT provisioning

				provision := LaptopProvision{
					LaptopID: fmt.Sprintf("LAPTOP-%d", time.Now().Unix()),
					Model:    "MacBook Pro 16-inch",
					SerialNo: fmt.Sprintf("SN-%d", time.Now().Unix()),
				}

				fmt.Printf("  → Laptop provisioned: %s (%s)\n", provision.Model, provision.LaptopID)
				return provision, nil
			})
			return err
		},

		// Provision Access
		func() error {
			var err error
			access, err = engine.Step(durableCtx, "provision-access", func() (AccessProvision, error) {
				fmt.Println("Setting up access credentials...")
				time.Sleep(2 * time.Second) // Simulate access provisioning

				provision := AccessProvision{
					Systems: []string{
						"Email",
						"Slack",
						"GitHub",
						"JIRA",
						"Confluence",
					},
					VPNSetup: true,
					BadgeID:  fmt.Sprintf("BADGE-%d", time.Now().Unix()),
				}

				fmt.Printf("  → Access provisioned: %d systems, Badge: %s\n", len(provision.Systems), provision.BadgeID)
				return provision, nil
			})
			return err
		},
	)

	if err != nil {
		return fmt.Errorf("parallel provisioning failed: %w", err)
	}

	// Step 4: Send Welcome Email (Sequential)
	fmt.Println("\n--- Sending Welcome Email ---")

	welcomeEmail, err := engine.Step(durableCtx, "send-welcome-email", func() (WelcomeEmail, error) {
		fmt.Println("Sending welcome email...")
		time.Sleep(1 * time.Second) // Simulate email sending

		email := WelcomeEmail{
			Sent:      true,
			MessageID: fmt.Sprintf("MSG-%d", time.Now().Unix()),
		}

		welcomeMessage := fmt.Sprintf(`
Welcome to the team, %s!

Your onboarding is complete:
- Employee ID: %s
- Laptop: %s (Serial: %s)
- Badge ID: %s
- Systems Access: %v

We're excited to have you on board!
`, employee.Name, employee.ID, laptop.Model, laptop.SerialNo, access.BadgeID, access.Systems)

		fmt.Println(welcomeMessage)
		fmt.Printf("  → Welcome email sent (Message ID: %s)\n", email.MessageID)

		return email, nil
	})

	if err != nil {
		return fmt.Errorf("failed to send welcome email: %w", err)
	}

	fmt.Println("\n=== Onboarding Workflow Completed Successfully ===")
	fmt.Printf("Employee %s is fully onboarded!\n", employee.Name)
	fmt.Printf("Total steps completed: 4 (1 sequential, 2 parallel, 1 sequential)\n")

	return nil
}

// OnboardingWithLoopExample demonstrates durability with loops
func OnboardingWithLoopExample(ctx context.Context, dbPath string, employees []string) error {
	workflowID := fmt.Sprintf("batch-onboarding-%d", time.Now().Unix())
	durableCtx, err := engine.NewContext(ctx, workflowID, dbPath)
	if err != nil {
		return fmt.Errorf("failed to create durable context: %w", err)
	}
	defer durableCtx.Close()

	fmt.Println("\n=== Batch Employee Onboarding (Loop Example) ===")

	// Process each employee in a loop
	for i, empName := range employees {
		stepID := fmt.Sprintf("onboard-employee-%d", i)

		_, err := engine.Step(durableCtx, stepID, func() (bool, error) {
			fmt.Printf("\nOnboarding employee #%d: %s\n", i+1, empName)
			time.Sleep(500 * time.Millisecond)

			// Each iteration gets a unique sequence number automatically
			// If the workflow crashes during iteration 2, it will resume from iteration 2
			fmt.Printf("  → %s onboarded successfully\n", empName)
			return true, nil
		})

		if err != nil {
			return fmt.Errorf("failed to onboard %s: %w", empName, err)
		}
	}

	fmt.Println("\n=== All employees onboarded successfully ===")
	return nil
}

// OnboardingWithConditionalExample demonstrates durability with conditionals
func OnboardingWithConditionalExample(ctx context.Context, dbPath string, employeeName string, isManager bool) error {
	workflowID := fmt.Sprintf("conditional-onboarding-%s-%d", employeeName, time.Now().Unix())
	durableCtx, err := engine.NewContext(ctx, workflowID, dbPath)
	if err != nil {
		return fmt.Errorf("failed to create durable context: %w", err)
	}
	defer durableCtx.Close()

	fmt.Println("\n=== Conditional Onboarding Example ===")

	// Standard onboarding
	_, err = engine.Step(durableCtx, "basic-setup", func() (bool, error) {
		fmt.Println("Setting up basic employee account...")
		time.Sleep(500 * time.Millisecond)
		return true, nil
	})
	if err != nil {
		return err
	}

	// Conditional: Extra steps for managers
	if isManager {
		_, err = engine.Step(durableCtx, "manager-training", func() (bool, error) {
			fmt.Println("Enrolling in manager training program...")
			time.Sleep(500 * time.Millisecond)
			return true, nil
		})
		if err != nil {
			return err
		}

		_, err = engine.Step(durableCtx, "manager-tools", func() (bool, error) {
			fmt.Println("Provisioning manager-specific tools...")
			time.Sleep(500 * time.Millisecond)
			return true, nil
		})
		if err != nil {
			return err
		}
	}

	// Final step for everyone
	_, err = engine.Step(durableCtx, "complete", func() (bool, error) {
		fmt.Printf("Onboarding complete for %s (Manager: %v)\n", employeeName, isManager)
		return true, nil
	})

	return err
}
