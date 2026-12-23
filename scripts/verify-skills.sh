#!/bin/bash
# Agent Skills Validation Script (agentic-obs v2 — Skills over MCP)
set -e

GREEN='\033[0;32m'
RED='\033[0;31m'
NC='\033[0m'

EXPECTED_SKILLS=(
    "streaming-assistant"
    "scene-designer"
    "audio-engineer"
    "preset-manager"
    "studio-mode-operator"
)

ISSUES=0
echo "=== agentic-obs v2 Agent Skills Validation (${#EXPECTED_SKILLS[@]} skills) ==="

for skill in "${EXPECTED_SKILLS[@]}"; do
    file="skills/$skill/SKILL.md"
    if [ ! -f "$file" ]; then
        echo -e "  ${RED}MISSING${NC} $file"
        ISSUES=1
        continue
    fi
    if ! grep -q "^name: $skill" "$file"; then
        echo -e "  ${RED}MISMATCH${NC} $file frontmatter name != $skill"
        ISSUES=1
        continue
    fi
    if ! grep -q "^description:" "$file"; then
        echo -e "  ${RED}MISSING${NC} $file frontmatter description"
        ISSUES=1
        continue
    fi
    if ! grep -q "$skill" skills/README.md; then
        echo -e "  ${RED}MISSING${NC} skills/README.md does not reference $skill"
        ISSUES=1
        continue
    fi
    echo -e "  ${GREEN}OK${NC} $skill ($file)"
done

exit $ISSUES
