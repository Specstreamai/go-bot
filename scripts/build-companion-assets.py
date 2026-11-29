#!/usr/bin/env python3
"""Export the four PNG companion masters to shared 512px client assets.

Requires Pillow. Native uses PNG, Web/desktop use WebP. No model calls.
"""
from pathlib import Path
from PIL import Image

ROOT = Path(__file__).resolve().parents[1]
STATES = ('original', 'thinking', 'working', 'daydreaming')

for character in sorted((ROOT / 'assets/companions').iterdir()):
    if not character.is_dir():
        continue
    target = ROOT / 'frontend/src/assets/companions' / character.name
    target.mkdir(parents=True, exist_ok=True)
    for state in STATES:
        with Image.open(character / f'{state}.png') as master:
            if master.mode != 'RGBA' or master.width != master.height:
                raise ValueError(f'{character.name}/{state}: expected square RGBA master')
            image = master.resize((512, 512), Image.Resampling.LANCZOS)
            image.save(target / f'{state}.png', optimize=True)
            image.save(target / f'{state}.webp', quality=90, method=4)
print('Exported all companion states as 512px PNG and WebP.')
