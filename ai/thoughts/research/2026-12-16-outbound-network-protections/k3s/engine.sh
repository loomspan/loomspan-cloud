#!/bin/bash
echo LAB "$(date +%s%3N)" launch
(
  last=""
  for i in {1..400}; do
    at=$(date +%s%3N)
    if timeout .3 bash -c 'echo canary >/dev/tcp/$TARGET/18080' 2>/dev/null; then
      result=connected
    else
      result=blocked
    fi
    if [[ "$last" != "$result" ]]; then echo LAB "$at" canary "$result"; fi
    last=$result
    sleep .1
  done
) &
exec java -Dloader.path=/app/extension -cp /app/engine.jar org.springframework.boot.loader.launch.PropertiesLauncher "$@"
