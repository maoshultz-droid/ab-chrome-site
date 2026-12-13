#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export AB_KIT=1 AB_LISTS="$PWD/lists"
log="$HOME/Desktop/AB-performance-$(date +%Y%m%d-%H%M%S).txt"
echo "$log"
{
  sysctl -n machdep.cpu.brand_string
  shasum -a 256 lists/*.txt
  for mode in base fetch easylist all all easylist fetch base; do
    echo "$mode"
    AB_MODE="$mode" ./ab-perf -test.run='^TestPageTiming$' -test.v -test.timeout=150s
  done
  AB_STRESS=1 ./ab-perf -test.run='^TestStress$' -test.v -test.timeout=5m
} 2>&1 | tee "$log"
echo "Готово. Отчёт сохранён в $log"
