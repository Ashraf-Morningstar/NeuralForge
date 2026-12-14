#!/usr/bin/env bash
set -euo pipefail
echo "=== NeuralForge Cross-Platform SWE + AI/ML Setup ==="
for cmd in go rustc python3 node docker kubectl git; do
  if command -v "$cmd" >/dev/null 2>&1; then
    echo "  [OK] $cmd -> $(command -v "$cmd")"
  else
    echo "  [MISSING] $cmd"
  fi
done
if command -v python3 >/dev/null 2>&1; then
  python3 -m pip install --user numpy pandas scipy scikit-learn fastapi uvicorn openai langchain mlflow onnx || true
fi
