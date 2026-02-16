#!/bin/bash

# Durable Execution Engine - Build and Run Script

echo "🚀 Building Durable Execution Engine..."

# Check if Go is installed
if ! command -v go &> /dev/null; then
    echo "❌ Go is not installed. Please install Go 1.21 or later."
    echo "   Visit: https://go.dev/dl/"
    exit 1
fi

echo "✓ Go version: $(go version)"

# Download dependencies
echo "📦 Downloading dependencies..."
go mod download

# Run tests
echo "🧪 Running tests..."
go test ./engine -v

# Build the application
echo "🔨 Building application..."
go build -o durable-engine main.go

if [ $? -eq 0 ]; then
    echo ""
    echo "✅ Build successful!"
    echo ""
    echo "📖 Quick Start:"
    echo "   ./durable-engine           # Run the interactive demo"
    echo "   ./durable-engine reset     # Reset the database"
    echo ""
    echo "🧪 Run tests:"
    echo "   go test ./engine -v        # Run all tests"
    echo "   go test ./engine -v -race  # Run with race detector"
    echo "   go test ./engine -cover    # Run with coverage"
    echo ""
    echo "💡 Try the demo:"
    echo "   1. Select option 1 (Employee Onboarding)"
    echo "   2. Press Ctrl+C during execution to simulate a crash"
    echo "   3. Run again and watch it resume from where it left off!"
else
    echo "❌ Build failed"
    exit 1
fi
