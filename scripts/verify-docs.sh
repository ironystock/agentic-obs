#!/bin/bash
# Documentation Consistency Verification Script (agentic-obs v2)
set -e

GREEN='\033[0;32m'
RED='\033[0;31m'
NC='\033[0m'

ISSUES=0

echo "=== agentic-obs v2 Documentation Verification ==="

REQUIRED_FILES=(
    "README.md"
    "CLAUDE.md"
    "PROJECT_PLAN.md"
    "CHANGELOG.md"
    "docs/README.md"
    "docs/QUICKSTART.md"
    "docs/TOOLS.md"
    "docs/RESOURCES.md"
    "docs/API.md"
    "docs/SCREENSHOTS.md"
    "docs/BUILD.md"
    "docs/TROUBLESHOOTING.md"
    "design/ARCHITECTURE.md"
    "design/ROADMAP.md"
    "design/decisions/README.md"
    "design/decisions/009-v2-clean-room-architecture.md"
    "skills/README.md"
)

for f in "${REQUIRED_FILES[@]}"; do
    if [ -f "$f" ]; then
        echo -e "  ${GREEN}OK${NC} $f"
    else
        echo -e "  ${RED}MISSING${NC} $f"
        ISSUES=1
    fi
done

# Verify v2 REST & MCP endpoints documented in docs/API.md
for ep in "/api/v1/status" "/api/v1/scenes" "/api/v1/audio" "/api/v1/events" "/mcp" "/.well-known/mcp/server-card.json" "/setup" "/screenshot/"; do
    if grep -q "$ep" docs/API.md 2>/dev/null; then
        echo -e "  ${GREEN}OK${NC} docs/API.md mentions $ep"
    else
        echo -e "  ${RED}MISSING${NC} docs/API.md missing $ep"
        ISSUES=1
    fi
done

# Ensure deprecated v1 mcpui-go is not imported in go.mod
if grep -q "mcpui-go" go.mod 2>/dev/null; then
    echo -e "  ${RED}FAIL${NC} deprecated mcpui-go found in go.mod"
    ISSUES=1
else
    echo -e "  ${GREEN}OK${NC} go.mod free of deprecated mcpui-go"
fi

exit $ISSUES
