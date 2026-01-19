#!/bin/bash
# CRUDKit Utility Script
# A comprehensive tool for managing the CRUDKit development environment

set -e

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
RED='\033[0;31m'
NC='\033[0m' # No Color

# Banner
function banner() {
    echo -e "${BLUE}"
    echo "   ______ ______  __  ______  __  __  __  ______    "
    echo "  / ____// __ \ \/ / / __ \ \/ / / // //_//  _/ _  _"
    echo " / /    / /_/ /\  / / / / /   / / ,<    / / / || ||"
    echo "/ /___ / _, _/ / / / /_/ /   / / /| | _/ /  \ \ \ \\"
    echo "\____//_/ |_| /_/ /_____/_/_/ /_/ |_|/___/   \_\_\\"
    echo "                                                    "
    echo -e "      ${GREEN}Production-Grade Go CRUD Library${NC}"
    echo -e "${NC}"
}

function help() {
    banner
    echo "Usage: ./crudkit.sh [command]"
    echo ""
    echo "Commands:"
    echo "  start       Start the example server (go run)"
    echo "  seed        Seed the local database with test data"
    echo "  migrate     Run database migrations"
    echo "  build       Build the project binary"
    echo "  test        Run all tests"
    echo "  clean       Remove build artifacts"
    echo "  docker:up   Start the Docker environment (Postgres + App + pgAdmin)"
    echo "  docker:down Stop the Docker environment"
    echo "  docker:logs View Docker logs"
    echo "  lint        Run golangci-lint (if installed)"
    echo "  fmt         Format code using go fmt"
    echo "  deps        Update dependencies (go mod tidy)"
    echo "  help        Show this help message"
    echo ""
}

# Commands

function start() {
    echo -e "${GREEN}Starting CRUDKit Environment...${NC}"
    
    # 1. Ensure Docker is running
    if ! docker info > /dev/null 2>&1; then
        echo -e "${RED}Error: Docker is not running.${NC} Please start Docker Desktop and try again."
        exit 1
    fi

    # 2. Start Postgres container if not running
    if [ ! "$(docker ps -q -f name=crudkit-postgres-1)" ]; then
        echo -e "${BLUE}Starting PostgreSQL container...${NC}"
        docker-compose up -d postgres
    fi

    # 3. Wait for Postgres to be ready
    echo -e "${BLUE}Waiting for Database...${NC}"
    until docker exec crudkit-postgres-1 pg_isready -U crudkit > /dev/null 2>&1; do
        echo -n "."
        sleep 1
    done
    echo -e "\n${GREEN}Database ready!${NC}"

    # 4. Set Env for Local Process (connecting to exposed port 5432)
    export DATABASE_URL="postgres://crudkit:crudkit@localhost:5432/crudkit?sslmode=disable"
    
    # 5. Run the Go Server
    echo -e "${BLUE}Starting Go Server...${NC}"
    echo -e "${GREEN}Dashboard will be available at http://localhost:8080${NC}"
    go run example/main.go
}

function seed() {
    echo -e "${BLUE}Seeding database...${NC}"
    go run example/main.go -seed
}

function migrate() {
    echo -e "${BLUE}Running migrations...${NC}"
    go run example/main.go -migrate
}

function build() {
    echo -e "${BLUE}Building CRUDKit...${NC}"
    mkdir -p bin
    go build -o bin/crudkit-server example/main.go
    echo -e "${GREEN}Build complete: bin/crudkit-server${NC}"
}

function test() {
    echo -e "${BLUE}Running tests...${NC}"
    go test ./... -v -cover
}

function clean() {
    echo -e "${BLUE}Cleaning artifacts...${NC}"
    rm -rf bin/
    rm -f example.db
    echo -e "${GREEN}Cleaned.${NC}"
}

function docker_up() {
    echo -e "${BLUE}Starting Docker environment...${NC}"
    docker-compose up -d --build
    echo -e "${GREEN}Docker stack running at http://localhost:8080${NC}"
}

function docker_down() {
    echo -e "${BLUE}Stopping Docker environment...${NC}"
    docker-compose down
}

function docker_logs() {
    docker-compose logs -f
}

function lint() {
    if command -v golangci-lint &> /dev/null; then
        echo -e "${BLUE}Running Linter...${NC}"
        golangci-lint run
    else
        echo -e "${RED}golangci-lint is not installed.${NC} Please install it first."
        exit 1
    fi
}

function fmt() {
    echo -e "${BLUE}Formatting code...${NC}"
    go fmt ./...
}

function deps() {
    echo -e "${BLUE}Updating dependencies...${NC}"
    go mod tidy
    echo -e "${GREEN}Dependencies updated.${NC}"
}

# Main Dispatch
case "$1" in
    start)
        start
        ;;
    seed)
        seed
        ;;
    migrate)
        migrate
        ;;
    build)
        build
        ;;
    test)
        test
        ;;
    clean)
        clean
        ;;
    docker:up)
        docker_up
        ;;
    docker:down)
        docker_down
        ;;
    docker:logs)
        docker_logs
        ;;
    lint)
        lint
        ;;
    fmt)
        fmt
        ;;
    deps)
        deps
        ;;
    help|*)
        help
        ;;
esac
