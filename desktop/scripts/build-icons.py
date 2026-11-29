"""Entry point for the shared App icon exporter (requires Pillow)."""
from pathlib import Path
import runpy

runpy.run_path(str(Path(__file__).resolve().parents[2] / 'scripts/build-app-icons.py'),
               run_name='__main__')
