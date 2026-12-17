#!/usr/bin/env bash
# Rebuild static/compiled.css whenever templates change. Needs the tailwindcss CLI.
cd "$(dirname "$0")/.." && exec tailwindcss -i main.css -o static/compiled.css --watch
